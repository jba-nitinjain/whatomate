package ext_crm

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type crmEventKind int

const (
	eventInbound crmEventKind = iota
	eventOutbound
)

type crmEvent struct {
	kind      crmEventKind
	orgID     uuid.UUID
	contactID uuid.UUID
}

var (
	workerMu   sync.RWMutex
	eventCh    chan crmEvent
	workerDB   *gorm.DB
	workerLog  *slog.Logger
	workerCtx  context.Context
	workerStop context.CancelFunc
)

// StartWorkerPool initializes the bounded 4-worker pool (capacity 1,000) for async CRM hooks.
func StartWorkerPool(ctx context.Context, db *gorm.DB, log *slog.Logger) {
	workerMu.Lock()
	defer workerMu.Unlock()

	if workerStop != nil {
		workerStop()
	}
	workerCtx, workerStop = context.WithCancel(ctx)
	workerDB = db
	workerLog = log
	eventCh = make(chan crmEvent, 1000)

	for i := 0; i < 4; i++ {
		go runWorker(workerCtx, eventCh, db, log)
	}
}

// StopWorkerPool cancels the worker context.
func StopWorkerPool() {
	workerMu.Lock()
	defer workerMu.Unlock()
	if workerStop != nil {
		workerStop()
		workerStop = nil
	}
}

// OnInboundMessage enqueues an inbound customer message event without blocking the caller.
func OnInboundMessage(orgID, contactID uuid.UUID) {
	enqueue(crmEvent{kind: eventInbound, orgID: orgID, contactID: contactID})
}

// OnOutboundMessage enqueues a manual staff Chat reply event without blocking the caller.
func OnOutboundMessage(orgID, contactID uuid.UUID) {
	enqueue(crmEvent{kind: eventOutbound, orgID: orgID, contactID: contactID})
}

func enqueue(ev crmEvent) {
	workerMu.RLock()
	ch := eventCh
	log := workerLog
	workerMu.RUnlock()
	if ch == nil {
		return
	}
	select {
	case ch <- ev:
	default:
		if log != nil {
			log.Warn("ext_crm event queue full, dropping event", "kind", ev.kind, "org_id", ev.orgID, "contact_id", ev.contactID)
		}
	}
}

func runWorker(ctx context.Context, ch <-chan crmEvent, db *gorm.DB, log *slog.Logger) {
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-ch:
			processEventSafe(ctx, db, log, ev)
		}
	}
}

func processEventSafe(parent context.Context, db *gorm.DB, log *slog.Logger, ev crmEvent) {
	defer func() {
		if r := recover(); r != nil && log != nil {
			log.Error("ext_crm worker panic recovered", "panic", r, "org_id", ev.orgID, "contact_id", ev.contactID)
		}
	}()
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()

	var err error
	if ev.kind == eventInbound {
		err = handleInbound(ctx, db, ev.orgID, ev.contactID)
	} else {
		err = handleOutbound(ctx, db, ev.orgID, ev.contactID)
	}
	if err != nil && log != nil {
		log.Error("ext_crm worker error", "kind", ev.kind, "org_id", ev.orgID, "contact_id", ev.contactID, "error", err)
	}
}

func handleInbound(ctx context.Context, db *gorm.DB, orgID, contactID uuid.UUID) error {
	now := time.Now().UTC()
	res := db.WithContext(ctx).Model(&Deal{}).
		Where("org_id = ? AND contact_id = ? AND status = ?", orgID, contactID, "open").
		Updates(map[string]any{
			"reply_state":     "pending_staff_reply",
			"last_message_at": now,
			"updated_at":      now,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		return nil
	}

	// No open deal: check 30-day campaign attribution first, then org-wide organic setting.
	var pipelineID, stageID uint
	var campaignID *uuid.UUID
	source := "organic"

	var rec struct {
		CampaignID uuid.UUID
	}
	cutoff := now.Add(-30 * 24 * time.Hour)
	err := db.WithContext(ctx).Table("bulk_message_recipients").
		Select("campaign_id").
		Where("contact_id = ? AND status IN ? AND sent_at >= ?", contactID, []string{"sent", "delivered", "read"}, cutoff).
		Order("sent_at DESC").
		Limit(1).
		Scan(&rec).Error
	if err == nil && rec.CampaignID != uuid.Nil {
		var cfg CampaignCRMConfig
		if err := db.WithContext(ctx).Where("campaign_id = ? AND org_id = ? AND auto_create_deal = ?", rec.CampaignID, orgID, true).First(&cfg).Error; err == nil {
			pipelineID = cfg.PipelineID
			stageID = cfg.StageID
			campaignID = &rec.CampaignID
			source = "campaign"
		}
	}

	if pipelineID == 0 {
		var settings CRMSettings
		if err := db.WithContext(ctx).Where("org_id = ? AND organic_tracking_enabled = ?", orgID, true).First(&settings).Error; err != nil {
			return nil // Organic tracking disabled and no matching campaign config.
		}
		var defPipeline Pipeline
		if err := db.WithContext(ctx).Where("org_id = ? AND is_default = ?", orgID, true).First(&defPipeline).Error; err != nil {
			if err := db.WithContext(ctx).Where("org_id = ?", orgID).Order("id ASC").First(&defPipeline).Error; err != nil {
				return nil
			}
		}
		var firstStage PipelineStage
		if err := db.WithContext(ctx).Where("pipeline_id = ?", defPipeline.ID).Order("position ASC, id ASC").First(&firstStage).Error; err != nil {
			return nil
		}
		pipelineID = defPipeline.ID
		stageID = firstStage.ID
	}

	var contactName string
	_ = db.WithContext(ctx).Table("contacts").Select("COALESCE(NULLIF(profile_name, ''), phone_number)").Where("id = ?", contactID).Scan(&contactName).Error
	if contactName == "" {
		contactName = "New Deal"
	}

	deal := Deal{
		OrgID:         orgID,
		PipelineID:    pipelineID,
		StageID:       stageID,
		ContactID:     contactID,
		CampaignID:    campaignID,
		Title:         contactName,
		Status:        "open",
		ReplyState:    "pending_staff_reply",
		Source:        source,
		LastMessageAt: &now,
	}
	createRes := db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&deal)
	if createRes.Error != nil {
		return createRes.Error
	}
	if createRes.RowsAffected == 0 {
		return db.WithContext(ctx).Model(&Deal{}).
			Where("org_id = ? AND pipeline_id = ? AND contact_id = ? AND status = ?", orgID, pipelineID, contactID, "open").
			Updates(map[string]any{
				"reply_state":     "pending_staff_reply",
				"last_message_at": now,
				"updated_at":      now,
			}).Error
	}
	return nil
}

func handleOutbound(ctx context.Context, db *gorm.DB, orgID, contactID uuid.UUID) error {
	now := time.Now().UTC()
	return db.WithContext(ctx).Model(&Deal{}).
		Where("org_id = ? AND contact_id = ? AND status = ?", orgID, contactID, "open").
		Updates(map[string]any{
			"reply_state": "pending_customer_reply",
			"updated_at":  now,
		}).Error
}
