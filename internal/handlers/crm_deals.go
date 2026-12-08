package handlers

import (
	"strings"

	"github.com/google/uuid"
	"github.com/nikyjain/whatomate/internal/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

// CreateCRMDeal handles POST /api/crm/deals.
func (a *App) CreateCRMDeal(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceCRM, models.ActionWrite)
	if err != nil {
		return nil
	}
	var req struct {
		PipelineID uuid.UUID  `json:"pipeline_id"`
		StageID    *uuid.UUID `json:"stage_id"`
		ContactID  uuid.UUID  `json:"contact_id"`
		Title      string     `json:"title"`
		Value      float64    `json:"value"`
		AssignedTo *uuid.UUID `json:"assigned_to"`
	}
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}
	if req.PipelineID == uuid.Nil || req.ContactID == uuid.Nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "pipeline_id and contact_id are required", nil, "")
	}
	if req.Value < 0 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Value cannot be negative", nil, "")
	}
	p, err := a.loadCRMPipeline(r, orgID, req.PipelineID)
	if err != nil {
		return nil
	}
	if len(p.Stages) == 0 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Pipeline has no stages", nil, "")
	}
	stage := &p.Stages[0]
	if req.StageID != nil {
		if stage = crmStageInPipeline(p, *req.StageID); stage == nil {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Stage not found in pipeline", nil, "")
		}
	}
	if !a.crmContactExists(orgID, req.ContactID) {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, "Contact not found", nil, "")
	}
	if req.AssignedTo != nil && !a.crmUserInOrg(orgID, *req.AssignedTo) {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Assigned user not found", nil, "")
	}
	status := crmStatusForStage(stage)
	if status == models.CRMDealOpen && crmHasOpenDeal(a.DB, orgID, p.ID, req.ContactID, uuid.Nil) {
		return r.SendErrorEnvelope(fasthttp.StatusConflict, "Contact already has an open deal in this pipeline", nil, "")
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		a.DB.Table("contacts").Select("COALESCE(NULLIF(profile_name, ''), phone_number)").Where("id = ?", req.ContactID).Scan(&title)
	}
	now := crmNow()
	deal := models.CRMDeal{
		OrganizationID: orgID, PipelineID: p.ID, StageID: stage.ID, ContactID: req.ContactID,
		AssignedTo: req.AssignedTo, Title: title, Value: req.Value, Status: status,
		ReplyState: models.CRMReplyPendingStaff, Source: models.CRMSourceManual, LastMessageAt: &now,
	}
	if err := a.DB.Create(&deal).Error; err != nil {
		if isCRMOpenDealConflict(err) {
			return r.SendErrorEnvelope(fasthttp.StatusConflict, "Contact already has an open deal in this pipeline", nil, "")
		}
		a.Log.Error("Failed to create CRM deal", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create deal", nil, "")
	}
	return r.SendEnvelope(a.crmDealResponse(&deal))
}

func (a *App) loadCRMDeal(r *fastglue.Request, orgID uuid.UUID) (*models.CRMDeal, error) {
	id, err := parsePathUUID(r, "id", "deal")
	if err != nil {
		return nil, err
	}
	return findByIDAndOrg[models.CRMDeal](a.DB, r, id, orgID, "Deal")
}

// GetCRMDeal handles GET /api/crm/deals/{id}.
func (a *App) GetCRMDeal(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceCRM, models.ActionRead)
	if err != nil {
		return nil
	}
	deal, err := a.loadCRMDeal(r, orgID)
	if err != nil {
		return nil
	}
	return r.SendEnvelope(a.crmDealResponse(deal))
}

// UpdateCRMDeal handles PUT /api/crm/deals/{id}. Setting status won/lost moves
// the deal to the pipeline's won/lost stage when there is one; reopening moves
// it to the first open stage.
func (a *App) UpdateCRMDeal(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceCRM, models.ActionWrite)
	if err != nil {
		return nil
	}
	deal, err := a.loadCRMDeal(r, orgID)
	if err != nil {
		return nil
	}
	var req struct {
		Title      *string  `json:"title"`
		Value      *float64 `json:"value"`
		AssignedTo *string  `json:"assigned_to"`
		Status     *string  `json:"status"`
	}
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}
	updates := map[string]any{"updated_at": crmNow()}
	if req.Title != nil {
		if strings.TrimSpace(*req.Title) == "" {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Title cannot be empty", nil, "")
		}
		updates["title"] = strings.TrimSpace(*req.Title)
	}
	if req.Value != nil {
		if *req.Value < 0 {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Value cannot be negative", nil, "")
		}
		updates["value"] = *req.Value
	}
	if req.AssignedTo != nil {
		if *req.AssignedTo == "" {
			updates["assigned_to"] = nil
		} else {
			uid, perr := uuid.Parse(*req.AssignedTo)
			if perr != nil || !a.crmUserInOrg(orgID, uid) {
				return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Assigned user not found", nil, "")
			}
			updates["assigned_to"] = uid
		}
	}
	if req.Status != nil && *req.Status != deal.Status {
		p, perr := a.loadCRMPipeline(r, orgID, deal.PipelineID)
		if perr != nil {
			return nil
		}
		stage, msg := crmStageForStatus(p, *req.Status)
		if msg != "" {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, msg, nil, "")
		}
		if *req.Status == models.CRMDealOpen && crmHasOpenDeal(a.DB, orgID, deal.PipelineID, deal.ContactID, deal.ID) {
			return r.SendErrorEnvelope(fasthttp.StatusConflict, "Contact already has another open deal in this pipeline", nil, "")
		}
		updates["status"] = *req.Status
		if stage != nil {
			updates["stage_id"] = stage.ID
		}
	}
	if err := a.DB.Model(&models.CRMDeal{}).Where("id = ?", deal.ID).Updates(updates).Error; err != nil {
		if isCRMOpenDealConflict(err) {
			return r.SendErrorEnvelope(fasthttp.StatusConflict, "Contact already has another open deal in this pipeline", nil, "")
		}
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to update deal", nil, "")
	}
	a.DB.First(deal, "id = ?", deal.ID)
	return r.SendEnvelope(a.crmDealResponse(deal))
}

// crmStageForStatus picks the stage a deal moves to when its status is set directly.
// A nil stage means "keep the current stage" (pipeline has no won/lost stage).
func crmStageForStatus(p *models.CRMPipeline, status string) (*models.CRMPipelineStage, string) {
	for i := range p.Stages {
		st := &p.Stages[i]
		if crmStatusForStage(st) == status {
			return st, ""
		}
	}
	switch status {
	case models.CRMDealWon, models.CRMDealLost:
		return nil, ""
	case models.CRMDealOpen:
		return nil, "Pipeline has no open stage"
	}
	return nil, "Invalid status"
}

// MoveCRMDeal handles PUT /api/crm/deals/{id}/move; the status follows the target stage.
func (a *App) MoveCRMDeal(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceCRM, models.ActionWrite)
	if err != nil {
		return nil
	}
	deal, err := a.loadCRMDeal(r, orgID)
	if err != nil {
		return nil
	}
	var req struct {
		StageID  uuid.UUID `json:"stage_id"`
		Position int       `json:"position"`
	}
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}
	p, err := a.loadCRMPipeline(r, orgID, deal.PipelineID)
	if err != nil {
		return nil
	}
	stage := crmStageInPipeline(p, req.StageID)
	if stage == nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Stage not found in pipeline", nil, "")
	}
	status := crmStatusForStage(stage)
	if status == models.CRMDealOpen && deal.Status != models.CRMDealOpen &&
		crmHasOpenDeal(a.DB, orgID, deal.PipelineID, deal.ContactID, deal.ID) {
		return r.SendErrorEnvelope(fasthttp.StatusConflict, "Contact already has another open deal in this pipeline", nil, "")
	}
	err = a.DB.Model(&models.CRMDeal{}).Where("id = ?", deal.ID).Updates(map[string]any{
		"stage_id": stage.ID, "position": req.Position, "status": status, "updated_at": crmNow(),
	}).Error
	if err != nil {
		if isCRMOpenDealConflict(err) {
			return r.SendErrorEnvelope(fasthttp.StatusConflict, "Contact already has another open deal in this pipeline", nil, "")
		}
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to move deal", nil, "")
	}
	a.DB.First(deal, "id = ?", deal.ID)
	return r.SendEnvelope(a.crmDealResponse(deal))
}

// DeleteCRMDeal handles DELETE /api/crm/deals/{id}.
func (a *App) DeleteCRMDeal(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceCRM, models.ActionDelete)
	if err != nil {
		return nil
	}
	deal, err := a.loadCRMDeal(r, orgID)
	if err != nil {
		return nil
	}
	if err := a.DB.Unscoped().Delete(&models.CRMDeal{}, "id = ?", deal.ID).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to delete deal", nil, "")
	}
	return r.SendEnvelope(map[string]any{"deleted": true})
}

// ListContactCRMDeals handles GET /api/crm/contacts/{id}/deals for the chat
// sidebar; agents with chat:read may view it.
func (a *App) ListContactCRMDeals(r *fastglue.Request) error {
	orgID, _, err := a.requireAnyPermission(r, models.ResourceCRM+":"+models.ActionRead, models.ResourceChat+":"+models.ActionRead)
	if err != nil {
		return nil
	}
	contactID, err := parsePathUUID(r, "id", "contact")
	if err != nil {
		return nil
	}
	var deals []models.CRMDeal
	if err := a.DB.Where("organization_id = ? AND contact_id = ?", orgID, contactID).
		Order("created_at DESC").Limit(50).Find(&deals).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to load deals", nil, "")
	}
	return r.SendEnvelope(map[string]any{"deals": a.enrichCRMDeals(deals)})
}
