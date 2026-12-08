package handlers

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nikyjain/whatomate/internal/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"gorm.io/gorm"
)

// CRMDealResponse is a deal plus the names the board and chat sidebar show.
type CRMDealResponse struct {
	models.CRMDeal
	ContactName  string `json:"contact_name"`
	ContactPhone string `json:"contact_phone"`
	StageName    string `json:"stage_name"`
	CampaignName string `json:"campaign_name,omitempty"`
	AssignedName string `json:"assigned_name,omitempty"`
}

const crmDefaultCurrency = "INR"

var errCRMOpenDealExists = errors.New("contact already has an open deal in this pipeline")

func crmDefaultStages() []models.CRMPipelineStage {
	return []models.CRMPipelineStage{
		{Name: "New", Color: "blue"},
		{Name: "Qualified", Color: "yellow"},
		{Name: "Proposal", Color: "purple"},
		{Name: "Won", Color: "green", IsWon: true},
		{Name: "Lost", Color: "red", IsLost: true},
	}
}

// crmStatusForStage is the deal status a stage implies.
func crmStatusForStage(st *models.CRMPipelineStage) string {
	switch {
	case st.IsWon:
		return models.CRMDealWon
	case st.IsLost:
		return models.CRMDealLost
	}
	return models.CRMDealOpen
}

// loadCRMPipeline loads an org's pipeline with its ordered stages, sending 404 if missing.
func (a *App) loadCRMPipeline(r *fastglue.Request, orgID, id uuid.UUID) (*models.CRMPipeline, error) {
	var p models.CRMPipeline
	err := a.DB.Where("id = ? AND organization_id = ?", id, orgID).
		Preload("Stages", func(db *gorm.DB) *gorm.DB { return db.Order("position ASC, created_at ASC") }).
		First(&p).Error
	if err != nil {
		_ = r.SendErrorEnvelope(fasthttp.StatusNotFound, "Pipeline not found", nil, "")
		return nil, errEnvelopeSent
	}
	return &p, nil
}

// crmStageInPipeline returns the stage when it belongs to the pipeline.
func crmStageInPipeline(p *models.CRMPipeline, stageID uuid.UUID) *models.CRMPipelineStage {
	for i := range p.Stages {
		if p.Stages[i].ID == stageID {
			return &p.Stages[i]
		}
	}
	return nil
}

// crmContactExists reports whether the contact belongs to the organisation.
func (a *App) crmContactExists(orgID, contactID uuid.UUID) bool {
	var n int64
	a.DB.Model(&models.Contact{}).Where("id = ? AND organization_id = ?", contactID, orgID).Count(&n)
	return n > 0
}

// crmUserInOrg reports whether the user is a member of the organisation.
func (a *App) crmUserInOrg(orgID, userID uuid.UUID) bool {
	var n int64
	a.DB.Model(&models.UserOrganization{}).Where("user_id = ? AND organization_id = ?", userID, orgID).Count(&n)
	if n > 0 {
		return true
	}
	a.DB.Model(&models.User{}).Where("id = ? AND organization_id = ?", userID, orgID).Count(&n)
	return n > 0
}

// crmHasOpenDeal reports whether the contact has another open deal in the pipeline.
func crmHasOpenDeal(db *gorm.DB, orgID, pipelineID, contactID uuid.UUID, exclude uuid.UUID) bool {
	var n int64
	q := db.Model(&models.CRMDeal{}).Where("organization_id = ? AND pipeline_id = ? AND contact_id = ? AND status = ?",
		orgID, pipelineID, contactID, models.CRMDealOpen)
	if exclude != uuid.Nil {
		q = q.Where("id <> ?", exclude)
	}
	q.Count(&n)
	return n > 0
}

func isCRMOpenDealConflict(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, errCRMOpenDealExists) ||
		strings.Contains(err.Error(), "idx_crm_deals_one_open_per_contact")
}

// enrichCRMDeals adds contact, stage, campaign and assignee names in four batched lookups.
func (a *App) enrichCRMDeals(deals []models.CRMDeal) []CRMDealResponse {
	out := make([]CRMDealResponse, len(deals))
	if len(deals) == 0 {
		return out
	}
	var contactIDs, stageIDs, campaignIDs, userIDs []uuid.UUID
	for _, d := range deals {
		contactIDs = append(contactIDs, d.ContactID)
		stageIDs = append(stageIDs, d.StageID)
		if d.CampaignID != nil {
			campaignIDs = append(campaignIDs, *d.CampaignID)
		}
		if d.AssignedTo != nil {
			userIDs = append(userIDs, *d.AssignedTo)
		}
	}
	type nameRow struct {
		ID    uuid.UUID
		Name  string
		Phone string
	}
	lookup := func(table, nameCol, phoneCol string, ids []uuid.UUID) map[uuid.UUID]nameRow {
		m := map[uuid.UUID]nameRow{}
		if len(ids) == 0 {
			return m
		}
		var rows []nameRow
		a.DB.Table(table).Select("id, "+nameCol+" AS name, "+phoneCol+" AS phone").Where("id IN ?", ids).Scan(&rows)
		for _, r := range rows {
			m[r.ID] = r
		}
		return m
	}
	contacts := lookup("contacts", "profile_name", "phone_number", contactIDs)
	stages := lookup("crm_pipeline_stages", "name", "''", stageIDs)
	campaigns := lookup("bulk_message_campaigns", "name", "''", campaignIDs)
	users := lookup("users", "full_name", "''", userIDs)
	for i, d := range deals {
		c := contacts[d.ContactID]
		out[i] = CRMDealResponse{CRMDeal: d, ContactName: c.Name, ContactPhone: c.Phone, StageName: stages[d.StageID].Name}
		if d.CampaignID != nil {
			out[i].CampaignName = campaigns[*d.CampaignID].Name
		}
		if d.AssignedTo != nil {
			out[i].AssignedName = users[*d.AssignedTo].Name
		}
	}
	return out
}

func (a *App) crmDealResponse(d *models.CRMDeal) CRMDealResponse {
	return a.enrichCRMDeals([]models.CRMDeal{*d})[0]
}

func crmNow() time.Time { return time.Now().UTC() }

// escapeLike escapes LIKE wildcards so user search text matches literally.
func escapeLike(s string) string {
	if len(s) > 200 {
		s = s[:200]
	}
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
