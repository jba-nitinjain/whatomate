package handlers

import (
	"strings"

	"github.com/google/uuid"
	"github.com/nikyjain/whatomate/internal/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"gorm.io/gorm"
)

type crmPipelineRequest struct {
	Name      *string `json:"name"`
	Currency  *string `json:"currency"`
	IsDefault *bool   `json:"is_default"`
}

// ListCRMPipelines handles GET /api/crm/pipelines. Chat agents may read the
// list so the contact sidebar can offer "add to pipeline".
func (a *App) ListCRMPipelines(r *fastglue.Request) error {
	orgID, _, err := a.requireAnyPermission(r, models.ResourceCRM+":"+models.ActionRead, models.ResourceChat+":"+models.ActionRead)
	if err != nil {
		return nil
	}
	var pipelines []models.CRMPipeline
	if err := a.DB.Where("organization_id = ?", orgID).
		Preload("Stages", func(db *gorm.DB) *gorm.DB { return db.Order("position ASC, created_at ASC") }).
		Order("is_default DESC, created_at ASC").Find(&pipelines).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to list pipelines", nil, "")
	}
	return r.SendEnvelope(map[string]any{"pipelines": pipelines})
}

// CreateCRMPipeline handles POST /api/crm/pipelines and seeds default stages.
func (a *App) CreateCRMPipeline(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceCRM, models.ActionWrite)
	if err != nil {
		return nil
	}
	var req crmPipelineRequest
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}
	if req.Name == nil || strings.TrimSpace(*req.Name) == "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Pipeline name is required", nil, "")
	}
	p := models.CRMPipeline{OrganizationID: orgID, Name: strings.TrimSpace(*req.Name), Currency: crmDefaultCurrency}
	if req.Currency != nil && strings.TrimSpace(*req.Currency) != "" {
		p.Currency = strings.ToUpper(strings.TrimSpace(*req.Currency))
	}
	err = a.DB.Transaction(func(tx *gorm.DB) error {
		var existing int64
		tx.Model(&models.CRMPipeline{}).Where("organization_id = ?", orgID).Count(&existing)
		p.IsDefault = existing == 0 || (req.IsDefault != nil && *req.IsDefault)
		if p.IsDefault {
			if err := tx.Model(&models.CRMPipeline{}).Where("organization_id = ?", orgID).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		if err := tx.Create(&p).Error; err != nil {
			return err
		}
		stages := crmDefaultStages()
		for i := range stages {
			stages[i].OrganizationID = orgID
			stages[i].PipelineID = p.ID
			stages[i].Position = i
		}
		return tx.Create(&stages).Error
	})
	if err != nil {
		a.Log.Error("Failed to create CRM pipeline", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create pipeline", nil, "")
	}
	created, err := a.loadCRMPipeline(r, orgID, p.ID)
	if err != nil {
		return nil
	}
	return r.SendEnvelope(created)
}

// UpdateCRMPipeline handles PUT /api/crm/pipelines/{id}.
func (a *App) UpdateCRMPipeline(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceCRM, models.ActionWrite)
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
	var req crmPipelineRequest
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}
	updates := map[string]any{}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Pipeline name is required", nil, "")
		}
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.Currency != nil && strings.TrimSpace(*req.Currency) != "" {
		updates["currency"] = strings.ToUpper(strings.TrimSpace(*req.Currency))
	}
	err = a.DB.Transaction(func(tx *gorm.DB) error {
		if req.IsDefault != nil && *req.IsDefault && !p.IsDefault {
			if err := tx.Model(&models.CRMPipeline{}).Where("organization_id = ?", orgID).Update("is_default", false).Error; err != nil {
				return err
			}
			updates["is_default"] = true
		}
		if len(updates) == 0 {
			return nil
		}
		return tx.Model(&models.CRMPipeline{}).Where("id = ?", p.ID).Updates(updates).Error
	})
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to update pipeline", nil, "")
	}
	updated, err := a.loadCRMPipeline(r, orgID, id)
	if err != nil {
		return nil
	}
	return r.SendEnvelope(updated)
}

// DeleteCRMPipeline handles DELETE /api/crm/pipelines/{id}: removes the
// pipeline with its stages, deals and campaign rules.
func (a *App) DeleteCRMPipeline(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceCRM, models.ActionDelete)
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
	err = a.DB.Transaction(func(tx *gorm.DB) error {
		for _, m := range []any{&models.CRMDeal{}, &models.CRMCampaignRule{}, &models.CRMPipelineStage{}} {
			if err := tx.Unscoped().Where("pipeline_id = ? AND organization_id = ?", p.ID, orgID).Delete(m).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&models.CRMSettings{}).Where("organization_id = ? AND organic_pipeline_id = ?", orgID, p.ID).
			Update("organic_pipeline_id", nil).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Delete(&models.CRMPipeline{}, "id = ?", p.ID).Error; err != nil {
			return err
		}
		if !p.IsDefault {
			return nil
		}
		var next models.CRMPipeline
		if tx.Where("organization_id = ?", orgID).Order("created_at ASC").First(&next).Error == nil {
			return tx.Model(&next).Update("is_default", true).Error
		}
		return nil
	})
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to delete pipeline", nil, "")
	}
	return r.SendEnvelope(map[string]any{"deleted": true})
}

type crmStageInput struct {
	ID     *uuid.UUID `json:"id"`
	Name   string     `json:"name"`
	Color  string     `json:"color"`
	IsWon  bool       `json:"is_won"`
	IsLost bool       `json:"is_lost"`
}

// ReplaceCRMStages handles PUT /api/crm/pipelines/{id}/stages. The body is the
// full ordered list; stages left out are deleted unless they still hold deals.
func (a *App) ReplaceCRMStages(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceCRM, models.ActionWrite)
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
	var req struct {
		Stages []crmStageInput `json:"stages"`
	}
	if err := a.decodeRequest(r, &req); err != nil {
		return nil
	}
	if msg := validateCRMStages(p, req.Stages); msg != "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, msg, nil, "")
	}
	kept := map[uuid.UUID]bool{}
	for _, s := range req.Stages {
		if s.ID != nil {
			kept[*s.ID] = true
		}
	}
	var removed []uuid.UUID
	for _, st := range p.Stages {
		if !kept[st.ID] {
			removed = append(removed, st.ID)
		}
	}
	if len(removed) > 0 {
		var deals, rules int64
		a.DB.Model(&models.CRMDeal{}).Where("stage_id IN ?", removed).Count(&deals)
		a.DB.Model(&models.CRMCampaignRule{}).Where("stage_id IN ?", removed).Count(&rules)
		if deals+rules > 0 {
			return r.SendErrorEnvelope(fasthttp.StatusConflict, "Move the deals and campaign rules out of a stage before removing it", nil, "")
		}
	}
	err = a.DB.Transaction(func(tx *gorm.DB) error {
		if len(removed) > 0 {
			if err := tx.Unscoped().Where("id IN ?", removed).Delete(&models.CRMPipelineStage{}).Error; err != nil {
				return err
			}
		}
		for i, s := range req.Stages {
			color := strings.TrimSpace(s.Color)
			if color == "" {
				color = "blue"
			}
			fields := map[string]any{"name": strings.TrimSpace(s.Name), "color": color, "position": i, "is_won": s.IsWon, "is_lost": s.IsLost}
			if s.ID != nil {
				if err := tx.Model(&models.CRMPipelineStage{}).Where("id = ?", *s.ID).Updates(fields).Error; err != nil {
					return err
				}
				// Deals follow their stage when it becomes (or stops being) won/lost.
				status := crmStatusForStage(&models.CRMPipelineStage{IsWon: s.IsWon, IsLost: s.IsLost})
				if err := tx.Model(&models.CRMDeal{}).Where("stage_id = ? AND status <> ?", *s.ID, status).
					Updates(map[string]any{"status": status, "updated_at": crmNow()}).Error; err != nil {
					return err
				}
				continue
			}
			st := models.CRMPipelineStage{OrganizationID: orgID, PipelineID: p.ID, Name: strings.TrimSpace(s.Name),
				Color: color, Position: i, IsWon: s.IsWon, IsLost: s.IsLost}
			if err := tx.Create(&st).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if isCRMOpenDealConflict(err) {
		return r.SendErrorEnvelope(fasthttp.StatusConflict, "Reopening this stage would give a contact two open deals in the pipeline", nil, "")
	}
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to save stages", nil, "")
	}
	updated, err := a.loadCRMPipeline(r, orgID, id)
	if err != nil {
		return nil
	}
	return r.SendEnvelope(updated)
}

func validateCRMStages(p *models.CRMPipeline, stages []crmStageInput) string {
	if len(stages) == 0 {
		return "A pipeline needs at least one stage"
	}
	if len(stages) > 30 {
		return "A pipeline can have at most 30 stages"
	}
	won, lost, open := 0, 0, 0
	seen := map[uuid.UUID]bool{}
	for _, s := range stages {
		if strings.TrimSpace(s.Name) == "" {
			return "Every stage needs a name"
		}
		if s.IsWon && s.IsLost {
			return "A stage cannot be both won and lost"
		}
		if s.ID != nil {
			if crmStageInPipeline(p, *s.ID) == nil || seen[*s.ID] {
				return "Unknown stage in list"
			}
			seen[*s.ID] = true
		}
		switch {
		case s.IsWon:
			won++
		case s.IsLost:
			lost++
		default:
			open++
		}
	}
	if won > 1 || lost > 1 {
		return "Only one won stage and one lost stage are allowed"
	}
	if open == 0 {
		return "A pipeline needs at least one open stage"
	}
	return ""
}
