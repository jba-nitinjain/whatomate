package handlers

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/nikyjain/whatomate/internal/contactutil"
	"github.com/nikyjain/whatomate/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CRM reply tracking runs off the request path on a small bounded pool, so a
// burst of campaign replies never blocks the webhook or floods the DB pool.
const (
	crmQueueSize       = 1000
	crmWorkers         = 4
	crmEventTimeout    = 5 * time.Second
	crmAttributionDays = 30
)

type crmEvent struct {
	inbound   bool
	orgID     uuid.UUID
	contactID uuid.UUID
}

// crmTrackInbound records that the customer wrote to us.
func (a *App) crmTrackInbound(orgID, contactID uuid.UUID) {
	a.crmEnqueue(crmEvent{inbound: true, orgID: orgID, contactID: contactID})
}

// crmTrackOutbound records that staff (not a bot or campaign) wrote to the customer.
func (a *App) crmTrackOutbound(orgID, contactID uuid.UUID) {
	a.crmEnqueue(crmEvent{orgID: orgID, contactID: contactID})
}

func (a *App) crmEnqueue(ev crmEvent) {
	if a.DB == nil || ev.orgID == uuid.Nil || ev.contactID == uuid.Nil {
		return
	}
	a.crmOnce.Do(func() {
		a.crmQueue = make(chan crmEvent, crmQueueSize)
		for i := 0; i < crmWorkers; i++ {
			go a.crmWorker()
		}
	})
	select {
	case a.crmQueue <- ev:
	default:
		a.Log.Warn("CRM event queue full, dropping event", "org_id", ev.orgID, "contact_id", ev.contactID)
	}
}

func (a *App) crmWorker() {
	for ev := range a.crmQueue {
		a.processCRMEventSafe(ev)
	}
}

func (a *App) processCRMEventSafe(ev crmEvent) {
	defer func() {
		if rec := recover(); rec != nil {
			a.Log.Error("CRM event panic recovered", "panic", rec, "contact_id", ev.contactID)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), crmEventTimeout)
	defer cancel()
	if err := a.processCRMEvent(a.DB.WithContext(ctx), ev); err != nil {
		a.Log.Error("CRM event failed", "error", err, "inbound", ev.inbound, "contact_id", ev.contactID)
	}
}

func (a *App) processCRMEvent(db *gorm.DB, ev crmEvent) error {
	now := crmNow()
	if !ev.inbound {
		return db.Model(&models.CRMDeal{}).
			Where("organization_id = ? AND contact_id = ? AND status = ?", ev.orgID, ev.contactID, models.CRMDealOpen).
			Updates(map[string]any{"reply_state": models.CRMReplyPendingCustomer, "updated_at": now}).Error
	}
	res := db.Model(&models.CRMDeal{}).
		Where("organization_id = ? AND contact_id = ? AND status = ?", ev.orgID, ev.contactID, models.CRMDealOpen).
		Updates(map[string]any{"reply_state": models.CRMReplyPendingStaff, "last_message_at": now, "updated_at": now})
	if res.Error != nil || res.RowsAffected > 0 {
		return res.Error
	}
	return crmAutoCreateDeal(db, ev.orgID, ev.contactID, now)
}

// crmAutoCreateDeal opens a deal for a contact with no open deal when a
// campaign rule or organic tracking says so.
func crmAutoCreateDeal(db *gorm.DB, orgID, contactID uuid.UUID, now time.Time) error {
	var contact models.Contact
	if err := db.Where("id = ? AND organization_id = ?", contactID, orgID).First(&contact).Error; err != nil {
		return nil
	}
	deal := models.CRMDeal{
		OrganizationID: orgID, ContactID: contactID, Status: models.CRMDealOpen,
		ReplyState: models.CRMReplyPendingStaff, LastMessageAt: &now,
		Title: contact.ProfileName,
	}
	if deal.Title == "" {
		deal.Title = contact.PhoneNumber
	}
	cutoff := now.Add(-crmAttributionDays * 24 * time.Hour)

	var rule models.CRMCampaignRule
	err := db.Table("bulk_message_recipients AS rcp").
		Select("cr.*").
		Joins("JOIN bulk_message_campaigns c ON c.id = rcp.campaign_id AND c.organization_id = ? AND c.deleted_at IS NULL", orgID).
		Joins("JOIN crm_campaign_rules cr ON cr.campaign_id = rcp.campaign_id AND cr.auto_create_deal AND cr.deleted_at IS NULL").
		Where("rcp.phone_number IN ? AND rcp.status IN ? AND rcp.sent_at >= ?", contactutil.PhoneVariants(contact.PhoneNumber),
			[]string{string(models.MessageStatusSent), string(models.MessageStatusDelivered), string(models.MessageStatusRead)}, cutoff).
		Order("rcp.sent_at DESC").Limit(1).Scan(&rule).Error
	if err != nil {
		return err
	}
	if rule.CampaignID != uuid.Nil {
		var seen int64
		db.Model(&models.CRMDeal{}).Where("organization_id = ? AND contact_id = ? AND campaign_id = ?", orgID, contactID, rule.CampaignID).Count(&seen)
		if seen > 0 {
			return nil // this campaign already produced a deal for the contact
		}
		deal.PipelineID, deal.StageID, deal.Source = rule.PipelineID, rule.StageID, models.CRMSourceCampaign
		campaignID := rule.CampaignID
		deal.CampaignID = &campaignID
	} else if !crmOrganicTarget(db, orgID, contactID, cutoff, &deal) {
		return nil
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&deal).Error
}

// crmOrganicTarget fills the organic pipeline's first open stage into deal.
// It declines when organic tracking is off or the contact had a deal in that
// pipeline within the attribution window (so a closed deal is not instantly reopened).
func crmOrganicTarget(db *gorm.DB, orgID, contactID uuid.UUID, cutoff time.Time, deal *models.CRMDeal) bool {
	var s models.CRMSettings
	if db.Where("organization_id = ? AND organic_tracking_enabled", orgID).First(&s).Error != nil {
		return false
	}
	var p models.CRMPipeline
	q := db.Where("organization_id = ?", orgID)
	if s.OrganicPipelineID != nil {
		q = q.Where("id = ?", *s.OrganicPipelineID)
	} else {
		q = q.Order("is_default DESC, created_at ASC")
	}
	if q.First(&p).Error != nil {
		return false
	}
	var stage models.CRMPipelineStage
	if db.Where("pipeline_id = ? AND NOT is_won AND NOT is_lost", p.ID).Order("position ASC").First(&stage).Error != nil {
		return false
	}
	var recent int64
	db.Model(&models.CRMDeal{}).Where("organization_id = ? AND pipeline_id = ? AND contact_id = ? AND updated_at >= ?",
		orgID, p.ID, contactID, cutoff).Count(&recent)
	if recent > 0 {
		return false
	}
	deal.PipelineID, deal.StageID, deal.Source = p.ID, stage.ID, models.CRMSourceOrganic
	return true
}
