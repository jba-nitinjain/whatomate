package handlers

import (
	"github.com/google/uuid"
	"github.com/nikyjain/whatomate/internal/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"gorm.io/gorm/clause"
)

// GetCRMSettings handles GET /api/crm/settings.
func (a *App) GetCRMSettings(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceCRM, models.ActionRead)
	if err != nil {
		return nil
	}
	var s models.CRMSettings
	a.DB.Where("organization_id = ?", orgID).First(&s)
	return r.SendEnvelope(map[string]any{
		"organic_tracking_enabled": s.OrganicTrackingEnabled,
		"organic_pipeline_id":      s.OrganicPipelineID,
	})
}

// UpdateCRMSettings handles PUT /api/crm/settings.
func (a *App) UpdateCRMSettings(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceCRM, models.ActionWrite)
	if err != nil {
		return nil
	}
	var req struct {
		OrganicTrackingEnabled bool       `json:"organic_tracking_enabled"`
		OrganicPipelineID      *uuid.UUID `json:"organic_pipeline_id"`
	}
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}
	if req.OrganicPipelineID != nil && *req.OrganicPipelineID == uuid.Nil {
		req.OrganicPipelineID = nil
	}
	if req.OrganicPipelineID != nil {
		if _, err := a.loadCRMPipeline(r, orgID, *req.OrganicPipelineID); err != nil {
			return nil
		}
	}
	s := models.CRMSettings{OrganizationID: orgID, OrganicTrackingEnabled: req.OrganicTrackingEnabled, OrganicPipelineID: req.OrganicPipelineID}
	if err := a.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "organization_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"organic_tracking_enabled", "organic_pipeline_id", "updated_at"}),
	}).Create(&s).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to save CRM settings", nil, "")
	}
	return r.SendEnvelope(map[string]any{
		"organic_tracking_enabled": s.OrganicTrackingEnabled,
		"organic_pipeline_id":      s.OrganicPipelineID,
	})
}

type crmCampaignRuleResponse struct {
	CampaignID     uuid.UUID `json:"campaign_id"`
	CampaignName   string    `json:"campaign_name"`
	CampaignStatus string    `json:"campaign_status"`
	AutoCreateDeal bool      `json:"auto_create_deal"`
	PipelineID     uuid.UUID `json:"pipeline_id"`
	StageID        uuid.UUID `json:"stage_id"`
}

// ListCRMCampaignRules handles GET /api/crm/campaign-rules.
func (a *App) ListCRMCampaignRules(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceCRM, models.ActionRead)
	if err != nil {
		return nil
	}
	rules := []crmCampaignRuleResponse{}
	if err := a.DB.Table("crm_campaign_rules AS r").
		Select("r.campaign_id, c.name AS campaign_name, c.status AS campaign_status, r.auto_create_deal, r.pipeline_id, r.stage_id").
		Joins("JOIN bulk_message_campaigns c ON c.id = r.campaign_id AND c.deleted_at IS NULL").
		Where("r.organization_id = ? AND r.deleted_at IS NULL", orgID).
		Order("r.updated_at DESC").Scan(&rules).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to load campaign rules", nil, "")
	}
	return r.SendEnvelope(map[string]any{"rules": rules})
}

// UpsertCRMCampaignRule handles PUT /api/crm/campaign-rules.
func (a *App) UpsertCRMCampaignRule(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceCRM, models.ActionWrite)
	if err != nil {
		return nil
	}
	var req struct {
		CampaignID     uuid.UUID `json:"campaign_id"`
		AutoCreateDeal bool      `json:"auto_create_deal"`
		PipelineID     uuid.UUID `json:"pipeline_id"`
		StageID        uuid.UUID `json:"stage_id"`
	}
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}
	if req.CampaignID == uuid.Nil || req.PipelineID == uuid.Nil || req.StageID == uuid.Nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "campaign_id, pipeline_id and stage_id are required", nil, "")
	}
	campaign, err := findByIDAndOrg[models.BulkMessageCampaign](a.DB, r, req.CampaignID, orgID, "Campaign")
	if err != nil {
		return nil
	}
	p, err := a.loadCRMPipeline(r, orgID, req.PipelineID)
	if err != nil {
		return nil
	}
	st := crmStageInPipeline(p, req.StageID)
	if st == nil || crmStatusForStage(st) != models.CRMDealOpen {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Choose an open stage of the pipeline", nil, "")
	}
	// campaign_id is globally unique and the campaign was checked to be ours,
	// so the conflict target can only ever hit this organisation's row.
	rule := models.CRMCampaignRule{OrganizationID: orgID, CampaignID: campaign.ID, AutoCreateDeal: req.AutoCreateDeal,
		PipelineID: p.ID, StageID: st.ID}
	if err := a.DB.Unscoped().Where("campaign_id = ? AND deleted_at IS NOT NULL", campaign.ID).Delete(&models.CRMCampaignRule{}).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to save campaign rule", nil, "")
	}
	if err := a.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "campaign_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"auto_create_deal", "pipeline_id", "stage_id", "updated_at"}),
	}).Create(&rule).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to save campaign rule", nil, "")
	}
	return r.SendEnvelope(crmCampaignRuleResponse{
		CampaignID: campaign.ID, CampaignName: campaign.Name, CampaignStatus: string(campaign.Status),
		AutoCreateDeal: req.AutoCreateDeal, PipelineID: p.ID, StageID: st.ID,
	})
}

// DeleteCRMCampaignRule handles DELETE /api/crm/campaign-rules/{campaignId}.
func (a *App) DeleteCRMCampaignRule(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceCRM, models.ActionDelete)
	if err != nil {
		return nil
	}
	campaignID, err := parsePathUUID(r, "campaignId", "campaign")
	if err != nil {
		return nil
	}
	res := a.DB.Unscoped().Where("campaign_id = ? AND organization_id = ?", campaignID, orgID).Delete(&models.CRMCampaignRule{})
	if res.Error != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to delete campaign rule", nil, "")
	}
	if res.RowsAffected == 0 {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, "Campaign rule not found", nil, "")
	}
	return r.SendEnvelope(map[string]any{"deleted": true})
}
