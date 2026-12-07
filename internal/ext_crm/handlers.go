package ext_crm

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AuthFunc checks a single resource:action permission and returns orgID, userID.
type AuthFunc func(r *fastglue.Request, resource, action string) (uuid.UUID, uuid.UUID, error)

// AnyAuthFunc checks if the caller has any of the given resource:action pairs.
type AnyAuthFunc func(r *fastglue.Request, pairs ...[2]string) (uuid.UUID, uuid.UUID, error)

type service struct {
	db      *gorm.DB
	log     *slog.Logger
	auth    AuthFunc
	anyAuth AnyAuthFunc
}

// Register wires all /api/ext/crm/* routes and starts the bounded async worker pool.
func Register(g *fastglue.Fastglue, db *gorm.DB, log *slog.Logger, auth AuthFunc, anyAuth AnyAuthFunc) {
	StartWorkerPool(context.Background(), db, log)
	s := &service{db: db, log: log, auth: auth, anyAuth: anyAuth}

	g.GET("/api/ext/crm/pipelines", s.listPipelines)
	g.POST("/api/ext/crm/pipelines", s.createPipeline)
	g.GET("/api/ext/crm/pipelines/{id}/board", s.getBoard)
	g.GET("/api/ext/crm/pipelines/{id}/stages/{stageId}/deals", s.listStageDeals)
	g.POST("/api/ext/crm/deals", s.createDeal)
	g.PATCH("/api/ext/crm/deals/{id}/move", s.moveDeal)
	g.PATCH("/api/ext/crm/deals/{id}", s.updateDeal)
	g.GET("/api/ext/crm/contacts/{contactId}/deals", s.listContactDeals)
	g.GET("/api/ext/crm/settings", s.getSettings)
	g.PUT("/api/ext/crm/settings", s.updateSettings)
	g.GET("/api/ext/crm/campaign-configs", s.listCampaignConfigs)
	g.PUT("/api/ext/crm/campaign-configs", s.upsertCampaignConfig)
}

func (s *service) listPipelines(r *fastglue.Request) error {
	orgID, _, err := s.auth(r, "crm.pipelines", "read")
	if err != nil {
		return nil
	}
	var pipelines []Pipeline
	if err := s.db.Where("org_id = ?", orgID).Order("is_default DESC, id ASC").Find(&pipelines).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to list pipelines", nil, "")
	}
	return r.SendEnvelope(pipelines)
}

func (s *service) createPipeline(r *fastglue.Request) error {
	orgID, _, err := s.auth(r, "crm.pipelines", "write")
	if err != nil {
		return nil
	}
	var req struct {
		Name      string `json:"name"`
		Currency  string `json:"currency"`
		IsDefault bool   `json:"is_default"`
	}
	if err := r.Decode(&req, "json"); err != nil || strings.TrimSpace(req.Name) == "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Pipeline name is required", nil, "")
	}
	if req.Currency == "" {
		req.Currency = "INR"
	}

	p := Pipeline{
		OrgID:     orgID,
		Name:      strings.TrimSpace(req.Name),
		Currency:  req.Currency,
		IsDefault: req.IsDefault,
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if req.IsDefault {
			_ = tx.Model(&Pipeline{}).Where("org_id = ?", orgID).Update("is_default", false).Error
		}
		if err := tx.Create(&p).Error; err != nil {
			return err
		}
		stages := []PipelineStage{
			{PipelineID: p.ID, Name: "New", Color: "blue", Position: 0},
			{PipelineID: p.ID, Name: "Qualified", Color: "yellow", Position: 1},
			{PipelineID: p.ID, Name: "Proposal", Color: "purple", Position: 2},
			{PipelineID: p.ID, Name: "Won", Color: "green", Position: 3, IsWon: true},
			{PipelineID: p.ID, Name: "Lost", Color: "orange", Position: 4, IsLost: true},
		}
		return tx.Create(&stages).Error
	})
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create pipeline", nil, "")
	}
	return r.SendEnvelope(p)
}

type dealWithContact struct {
	Deal
	ContactName  string `json:"contact_name"`
	ContactPhone string `json:"contact_phone"`
}

func (s *service) enrichDeals(deals []Deal) []dealWithContact {
	out := make([]dealWithContact, len(deals))
	if len(deals) == 0 {
		return out
	}
	ids := make([]uuid.UUID, 0, len(deals))
	for _, d := range deals {
		ids = append(ids, d.ContactID)
	}
	type contactRow struct {
		ID          uuid.UUID
		ProfileName string
		PhoneNumber string
	}
	var rows []contactRow
	_ = s.db.Table("contacts").Select("id, profile_name, phone_number").Where("id IN ?", ids).Scan(&rows).Error
	byID := make(map[uuid.UUID]contactRow, len(rows))
	for _, c := range rows {
		byID[c.ID] = c
	}
	for i, d := range deals {
		c := byID[d.ContactID]
		out[i] = dealWithContact{
			Deal:         d,
			ContactName:  c.ProfileName,
			ContactPhone: c.PhoneNumber,
		}
	}
	return out
}

func (s *service) getBoard(r *fastglue.Request) error {
	orgID, _, err := s.auth(r, "crm.pipelines", "read")
	if err != nil {
		return nil
	}
	pipelineID, err := strconv.ParseUint(r.PathParams.String("id"), 10, 64)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid pipeline ID", nil, "")
	}
	var pipeline Pipeline
	if err := s.db.Where("id = ? AND org_id = ?", pipelineID, orgID).First(&pipeline).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, "Pipeline not found", nil, "")
	}

	var stages []PipelineStage
	if err := s.db.Where("pipeline_id = ?", pipeline.ID).Order("position ASC, id ASC").Find(&stages).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to load stages", nil, "")
	}

	replyState := strings.TrimSpace(string(r.RequestCtx.QueryArgs().Peek("reply_state")))
	search := strings.TrimSpace(string(r.RequestCtx.QueryArgs().Peek("search")))

	dealsByStage := make(map[uint][]dealWithContact, len(stages))
	for _, st := range stages {
		q := s.db.Where("org_id = ? AND pipeline_id = ? AND stage_id = ? AND status = ?", orgID, pipeline.ID, st.ID, "open")
		if replyState != "" {
			q = q.Where("reply_state = ?", replyState)
		}
		if search != "" {
			q = q.Where("title ILIKE ?", "%"+search+"%")
		}
		var stageDeals []Deal
		_ = q.Order("last_message_at DESC NULLS LAST, id DESC").Limit(50).Find(&stageDeals).Error
		dealsByStage[st.ID] = s.enrichDeals(stageDeals)
	}

	type stageAgg struct {
		StageID    uint
		Count      int64
		TotalValue float64
	}
	var aggs []stageAgg
	_ = s.db.Model(&Deal{}).
		Select("stage_id, COUNT(*) AS count, COALESCE(SUM(value), 0) AS total_value").
		Where("org_id = ? AND pipeline_id = ? AND status = ?", orgID, pipeline.ID, "open").
		Group("stage_id").
		Scan(&aggs).Error

	countByStage := make(map[uint]int64, len(aggs))
	var totalValue float64
	for _, a := range aggs {
		countByStage[a.StageID] = a.Count
		totalValue += a.TotalValue
	}

	var wonCount, closedCount int64
	_ = s.db.Model(&Deal{}).Where("org_id = ? AND pipeline_id = ? AND status = ?", orgID, pipeline.ID, "won").Count(&wonCount).Error
	_ = s.db.Model(&Deal{}).Where("org_id = ? AND pipeline_id = ? AND status IN ?", orgID, pipeline.ID, []string{"won", "lost"}).Count(&closedCount).Error
	wonRate := 0.0
	if closedCount > 0 {
		wonRate = float64(wonCount) / float64(closedCount) * 100.0
	}

	return r.SendEnvelope(map[string]any{
		"pipeline":       pipeline,
		"stages":         stages,
		"deals_by_stage": dealsByStage,
		"analytics": map[string]any{
			"total_value":    totalValue,
			"count_by_stage": countByStage,
			"won_rate":       wonRate,
		},
	})
}

func (s *service) listStageDeals(r *fastglue.Request) error {
	orgID, _, err := s.auth(r, "crm.pipelines", "read")
	if err != nil {
		return nil
	}
	pipelineID, err := strconv.ParseUint(r.PathParams.String("id"), 10, 64)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid pipeline ID", nil, "")
	}
	stageID, err := strconv.ParseUint(r.PathParams.String("stageId"), 10, 64)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid stage ID", nil, "")
	}
	offset, _ := strconv.Atoi(string(r.RequestCtx.QueryArgs().Peek("offset")))
	limit, _ := strconv.Atoi(string(r.RequestCtx.QueryArgs().Peek("limit")))
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	var deals []Deal
	if err := s.db.Where("org_id = ? AND pipeline_id = ? AND stage_id = ? AND status = ?", orgID, pipelineID, stageID, "open").
		Order("last_message_at DESC NULLS LAST, id DESC").
		Offset(offset).Limit(limit).
		Find(&deals).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to load deals", nil, "")
	}
	return r.SendEnvelope(s.enrichDeals(deals))
}

func (s *service) createDeal(r *fastglue.Request) error {
	orgID, _, err := s.auth(r, "crm.pipelines", "write")
	if err != nil {
		return nil
	}
	var req struct {
		PipelineID uint       `json:"pipeline_id"`
		StageID    uint       `json:"stage_id"`
		ContactID  uuid.UUID  `json:"contact_id"`
		AssignedTo *uuid.UUID `json:"assigned_to"`
		Title      string     `json:"title"`
		Value      float64    `json:"value"`
		Source     string     `json:"source"`
	}
	if err := r.Decode(&req, "json"); err != nil || req.ContactID == uuid.Nil || req.PipelineID == 0 || req.StageID == 0 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "pipeline_id, stage_id, and contact_id are required", nil, "")
	}
	if strings.TrimSpace(req.Title) == "" {
		req.Title = "New Deal"
	}
	if req.Source == "" {
		req.Source = "manual"
	}
	now := time.Now().UTC()
	deal := Deal{
		OrgID:         orgID,
		PipelineID:    req.PipelineID,
		StageID:       req.StageID,
		ContactID:     req.ContactID,
		AssignedTo:    req.AssignedTo,
		Title:         strings.TrimSpace(req.Title),
		Value:         req.Value,
		Status:        "open",
		ReplyState:    "pending_staff_reply",
		Source:        req.Source,
		LastMessageAt: &now,
	}
	if err := s.db.Create(&deal).Error; err != nil {
		if strings.Contains(err.Error(), "idx_ext_deals_one_open_per_contact") || strings.Contains(err.Error(), "duplicate key") {
			return r.SendErrorEnvelope(fasthttp.StatusConflict, "Contact already has an open deal in this pipeline", nil, "")
		}
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create deal", nil, "")
	}
	return r.SendEnvelope(deal)
}

func (s *service) moveDeal(r *fastglue.Request) error {
	orgID, _, err := s.auth(r, "crm.pipelines", "write")
	if err != nil {
		return nil
	}
	dealID, err := strconv.ParseUint(r.PathParams.String("id"), 10, 64)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid deal ID", nil, "")
	}
	var req struct {
		StageID  uint `json:"stage_id"`
		Position int  `json:"position"`
	}
	if err := r.Decode(&req, "json"); err != nil || req.StageID == 0 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "stage_id is required", nil, "")
	}

	var deal Deal
	if err := s.db.Where("id = ? AND org_id = ?", dealID, orgID).First(&deal).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, "Deal not found", nil, "")
	}
	var stage PipelineStage
	if err := s.db.Where("id = ? AND pipeline_id = ?", req.StageID, deal.PipelineID).First(&stage).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Target stage not found in pipeline", nil, "")
	}

	newStatus := "open"
	if stage.IsWon {
		newStatus = "won"
	} else if stage.IsLost {
		newStatus = "lost"
	}

	if err := s.db.Model(&deal).Updates(map[string]any{
		"stage_id":   stage.ID,
		"position":   req.Position,
		"status":     newStatus,
		"updated_at": time.Now().UTC(),
	}).Error; err != nil {
		if strings.Contains(err.Error(), "idx_ext_deals_one_open_per_contact") || strings.Contains(err.Error(), "duplicate key") {
			return r.SendErrorEnvelope(fasthttp.StatusConflict, "Contact already has another open deal in this pipeline", nil, "")
		}
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to move deal", nil, "")
	}
	deal.StageID = stage.ID
	deal.Position = req.Position
	deal.Status = newStatus
	return r.SendEnvelope(deal)
}

func (s *service) updateDeal(r *fastglue.Request) error {
	orgID, _, err := s.auth(r, "crm.pipelines", "write")
	if err != nil {
		return nil
	}
	dealID, err := strconv.ParseUint(r.PathParams.String("id"), 10, 64)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid deal ID", nil, "")
	}
	var req struct {
		Title      *string    `json:"title"`
		Value      *float64   `json:"value"`
		AssignedTo *uuid.UUID `json:"assigned_to"`
		Status     *string    `json:"status"`
	}
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid request body", nil, "")
	}

	updates := map[string]any{"updated_at": time.Now().UTC()}
	if req.Title != nil {
		updates["title"] = strings.TrimSpace(*req.Title)
	}
	if req.Value != nil {
		updates["value"] = *req.Value
	}
	if req.AssignedTo != nil {
		updates["assigned_to"] = req.AssignedTo
	}
	if req.Status != nil {
		st := *req.Status
		if st != "open" && st != "won" && st != "lost" {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid status", nil, "")
		}
		updates["status"] = st
	}

	res := s.db.Model(&Deal{}).Where("id = ? AND org_id = ?", dealID, orgID).Updates(updates)
	if res.Error != nil {
		if strings.Contains(res.Error.Error(), "idx_ext_deals_one_open_per_contact") || strings.Contains(res.Error.Error(), "duplicate key") {
			return r.SendErrorEnvelope(fasthttp.StatusConflict, "Contact already has another open deal in this pipeline", nil, "")
		}
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to update deal", nil, "")
	}
	if res.RowsAffected == 0 {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, "Deal not found", nil, "")
	}
	var deal Deal
	_ = s.db.Where("id = ? AND org_id = ?", dealID, orgID).First(&deal).Error
	return r.SendEnvelope(deal)
}

func (s *service) listContactDeals(r *fastglue.Request) error {
	orgID, _, err := s.anyAuth(r, [2]string{"crm.pipelines", "read"}, [2]string{"chat", "read"})
	if err != nil {
		return nil
	}
	contactID, err := uuid.Parse(r.PathParams.String("contactId"))
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid contact ID", nil, "")
	}
	var deals []Deal
	if err := s.db.Where("org_id = ? AND contact_id = ?", orgID, contactID).Order("id DESC").Find(&deals).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to load contact deals", nil, "")
	}
	return r.SendEnvelope(deals)
}

func (s *service) getSettings(r *fastglue.Request) error {
	orgID, _, err := s.auth(r, "crm.pipelines", "read")
	if err != nil {
		return nil
	}
	var settings CRMSettings
	if err := s.db.Where("org_id = ?", orgID).First(&settings).Error; err != nil {
		settings = CRMSettings{OrgID: orgID, OrganicTrackingEnabled: false}
	}
	return r.SendEnvelope(settings)
}

func (s *service) updateSettings(r *fastglue.Request) error {
	orgID, _, err := s.auth(r, "crm.pipelines", "write")
	if err != nil {
		return nil
	}
	var req struct {
		OrganicTrackingEnabled bool `json:"organic_tracking_enabled"`
	}
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid request body", nil, "")
	}
	settings := CRMSettings{OrgID: orgID, OrganicTrackingEnabled: req.OrganicTrackingEnabled}
	if err := s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "org_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"organic_tracking_enabled", "updated_at"}),
	}).Create(&settings).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to save settings", nil, "")
	}
	return r.SendEnvelope(settings)
}

func (s *service) listCampaignConfigs(r *fastglue.Request) error {
	orgID, _, err := s.auth(r, "crm.pipelines", "read")
	if err != nil {
		return nil
	}
	var configs []CampaignCRMConfig
	if err := s.db.Where("org_id = ?", orgID).Order("updated_at DESC").Find(&configs).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to load campaign configs", nil, "")
	}
	return r.SendEnvelope(configs)
}

func (s *service) upsertCampaignConfig(r *fastglue.Request) error {
	orgID, _, err := s.auth(r, "crm.pipelines", "write")
	if err != nil {
		return nil
	}
	var req struct {
		CampaignID     uuid.UUID `json:"campaign_id"`
		AutoCreateDeal bool      `json:"auto_create_deal"`
		PipelineID     uint      `json:"pipeline_id"`
		StageID        uint      `json:"stage_id"`
	}
	if err := r.Decode(&req, "json"); err != nil || req.CampaignID == uuid.Nil || req.PipelineID == 0 || req.StageID == 0 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "campaign_id, pipeline_id, and stage_id are required", nil, "")
	}
	cfg := CampaignCRMConfig{
		CampaignID:     req.CampaignID,
		OrgID:          orgID,
		AutoCreateDeal: req.AutoCreateDeal,
		PipelineID:     req.PipelineID,
		StageID:        req.StageID,
	}
	if err := s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "campaign_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"auto_create_deal", "pipeline_id", "stage_id", "updated_at"}),
	}).Create(&cfg).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to save campaign config", nil, "")
	}
	return r.SendEnvelope(cfg)
}
