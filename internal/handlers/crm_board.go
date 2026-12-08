package handlers

import (
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/nikyjain/whatomate/internal/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"gorm.io/gorm"
)

const crmBoardPageSize = 50

// crmDealFilter scopes the deals of one stage, honouring the board filters.
func (a *App) crmDealFilter(r *fastglue.Request, orgID, userID uuid.UUID, st *models.CRMPipelineStage) *gorm.DB {
	q := a.DB.Model(&models.CRMDeal{}).
		Where("crm_deals.organization_id = ? AND crm_deals.stage_id = ? AND crm_deals.status = ?", orgID, st.ID, crmStatusForStage(st))
	args := r.RequestCtx.QueryArgs()
	if rs := strings.TrimSpace(string(args.Peek("reply_state"))); rs == models.CRMReplyPendingStaff || rs == models.CRMReplyPendingCustomer {
		q = q.Where("crm_deals.reply_state = ?", rs)
	}
	switch at := strings.TrimSpace(string(args.Peek("assigned_to"))); at {
	case "":
	case "me":
		q = q.Where("crm_deals.assigned_to = ?", userID)
	default:
		if id, err := uuid.Parse(at); err == nil {
			q = q.Where("crm_deals.assigned_to = ?", id)
		}
	}
	if s := strings.TrimSpace(string(args.Peek("search"))); s != "" {
		like := "%" + escapeLike(s) + "%"
		q = q.Joins("LEFT JOIN contacts ON contacts.id = crm_deals.contact_id").
			Where("crm_deals.title ILIKE ? OR contacts.profile_name ILIKE ? OR contacts.phone_number ILIKE ?", like, like, like)
	}
	return q
}

// crmStageDeals returns one page of a stage's deals plus whether more exist.
func (a *App) crmStageDeals(r *fastglue.Request, orgID, userID uuid.UUID, st *models.CRMPipelineStage, offset, limit int) ([]CRMDealResponse, bool) {
	var deals []models.CRMDeal
	a.crmDealFilter(r, orgID, userID, st).
		Select("crm_deals.*").
		Order("crm_deals.last_message_at DESC NULLS LAST, crm_deals.created_at DESC").
		Offset(offset).Limit(limit + 1).Find(&deals)
	more := len(deals) > limit
	if more {
		deals = deals[:limit]
	}
	return a.enrichCRMDeals(deals), more
}

// GetCRMBoard handles GET /api/crm/pipelines/{id}/board.
func (a *App) GetCRMBoard(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceCRM, models.ActionRead)
	if err != nil {
		return nil
	}
	id, err := parsePathUUID(r, "id", "pipeline")
	if err != nil {
		return nil
	}
	p, err := a.loadCRMPipeline(r, orgID, id)
	if err != nil {
		return nil
	}
	dealsByStage := make(map[string][]CRMDealResponse, len(p.Stages))
	hasMore := make(map[string]bool, len(p.Stages))
	for i := range p.Stages {
		st := &p.Stages[i]
		deals, more := a.crmStageDeals(r, orgID, userID, st, 0, crmBoardPageSize)
		dealsByStage[st.ID.String()] = deals
		hasMore[st.ID.String()] = more
	}
	return r.SendEnvelope(map[string]any{
		"pipeline":       p,
		"deals_by_stage": dealsByStage,
		"has_more":       hasMore,
		"analytics":      a.crmAnalytics(orgID, p.ID),
	})
}

// crmAnalytics summarises a pipeline with SQL aggregates (filters ignored).
func (a *App) crmAnalytics(orgID, pipelineID uuid.UUID) map[string]any {
	type agg struct {
		StageID uuid.UUID
		Status  string
		Count   int64
		Total   float64
	}
	var rows []agg
	a.DB.Model(&models.CRMDeal{}).
		Select("stage_id, status, COUNT(*) AS count, COALESCE(SUM(value), 0) AS total").
		Where("organization_id = ? AND pipeline_id = ?", orgID, pipelineID).
		Group("stage_id, status").Scan(&rows)

	countByStage, valueByStage := map[string]int64{}, map[string]float64{}
	var openValue float64
	var won, lost int64
	for _, row := range rows {
		key := row.StageID.String()
		switch row.Status {
		case models.CRMDealOpen:
			openValue += row.Total
		case models.CRMDealWon:
			won += row.Count
		case models.CRMDealLost:
			lost += row.Count
		}
		countByStage[key] += row.Count
		valueByStage[key] += row.Total
	}
	var waiting int64
	a.DB.Model(&models.CRMDeal{}).Where("organization_id = ? AND pipeline_id = ? AND status = ? AND reply_state = ?",
		orgID, pipelineID, models.CRMDealOpen, models.CRMReplyPendingStaff).Count(&waiting)
	wonRate := 0.0
	if won+lost > 0 {
		wonRate = float64(won) / float64(won+lost) * 100
	}
	return map[string]any{
		"open_value":          openValue,
		"count_by_stage":      countByStage,
		"value_by_stage":      valueByStage,
		"won_count":           won,
		"lost_count":          lost,
		"won_rate":            wonRate,
		"pending_staff_reply": waiting,
	}
}

// ListCRMStageDeals handles GET /api/crm/pipelines/{id}/stages/{stageId}/deals ("load more").
func (a *App) ListCRMStageDeals(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceCRM, models.ActionRead)
	if err != nil {
		return nil
	}
	id, err := parsePathUUID(r, "id", "pipeline")
	if err != nil {
		return nil
	}
	stageID, err := parsePathUUID(r, "stageId", "stage")
	if err != nil {
		return nil
	}
	p, err := a.loadCRMPipeline(r, orgID, id)
	if err != nil {
		return nil
	}
	st := crmStageInPipeline(p, stageID)
	if st == nil {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, "Stage not found", nil, "")
	}
	args := r.RequestCtx.QueryArgs()
	offset, _ := strconv.Atoi(string(args.Peek("offset")))
	limit, _ := strconv.Atoi(string(args.Peek("limit")))
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 100 {
		limit = crmBoardPageSize
	}
	deals, more := a.crmStageDeals(r, orgID, userID, st, offset, limit)
	return r.SendEnvelope(map[string]any{"deals": deals, "has_more": more})
}
