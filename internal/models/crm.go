package models

import (
	"time"

	"github.com/google/uuid"
)

// CRM deal status values.
const (
	CRMDealOpen = "open"
	CRMDealWon  = "won"
	CRMDealLost = "lost"
)

// CRM deal reply states: who owes the next message.
const (
	CRMReplyPendingStaff    = "pending_staff_reply"
	CRMReplyPendingCustomer = "pending_customer_reply"
)

// CRM deal sources.
const (
	CRMSourceManual   = "manual"
	CRMSourceCampaign = "campaign"
	CRMSourceOrganic  = "organic"
)

// CRMPipeline is an organisation's sales/support pipeline.
type CRMPipeline struct {
	BaseModel
	OrganizationID uuid.UUID          `gorm:"type:uuid;index;not null" json:"organization_id"`
	Name           string             `gorm:"size:120;not null" json:"name"`
	Currency       string             `gorm:"size:10;not null;default:'INR'" json:"currency"`
	IsDefault      bool               `gorm:"not null;default:false" json:"is_default"`
	Stages         []CRMPipelineStage `gorm:"foreignKey:PipelineID" json:"stages"`
}

func (CRMPipeline) TableName() string { return "crm_pipelines" }

// CRMPipelineStage is an ordered column of a pipeline. A won/lost stage
// closes the deals moved into it.
type CRMPipelineStage struct {
	BaseModel
	OrganizationID uuid.UUID `gorm:"type:uuid;index;not null" json:"-"`
	PipelineID     uuid.UUID `gorm:"type:uuid;index;not null" json:"pipeline_id"`
	Name           string    `gorm:"size:80;not null" json:"name"`
	Color          string    `gorm:"size:20;not null;default:'blue'" json:"color"`
	Position       int       `gorm:"not null;default:0" json:"position"`
	IsWon          bool      `gorm:"not null;default:false" json:"is_won"`
	IsLost         bool      `gorm:"not null;default:false" json:"is_lost"`
}

func (CRMPipelineStage) TableName() string { return "crm_pipeline_stages" }

// CRMDeal tracks one contact through a pipeline. Only one open deal per
// contact and pipeline is allowed (partial unique index in getIndexes).
// It holds no DB foreign keys to contacts/campaigns so existing hard-delete
// jobs keep working.
type CRMDeal struct {
	BaseModel
	OrganizationID uuid.UUID  `gorm:"type:uuid;index;not null" json:"organization_id"`
	PipelineID     uuid.UUID  `gorm:"type:uuid;index;not null" json:"pipeline_id"`
	StageID        uuid.UUID  `gorm:"type:uuid;index;not null" json:"stage_id"`
	ContactID      uuid.UUID  `gorm:"type:uuid;index;not null" json:"contact_id"`
	CampaignID     *uuid.UUID `gorm:"type:uuid;index" json:"campaign_id"`
	AssignedTo     *uuid.UUID `gorm:"type:uuid;index" json:"assigned_to"`
	Title          string     `gorm:"size:200;not null" json:"title"`
	Value          float64    `gorm:"type:numeric(14,2);not null;default:0" json:"value"`
	Status         string     `gorm:"size:20;not null;default:'open';index" json:"status"`
	ReplyState     string     `gorm:"size:32;not null;default:'pending_staff_reply';index" json:"reply_state"`
	Source         string     `gorm:"size:20;not null;default:'manual'" json:"source"`
	Position       int        `gorm:"not null;default:0" json:"position"`
	LastMessageAt  *time.Time `json:"last_message_at"`
}

func (CRMDeal) TableName() string { return "crm_deals" }

// CRMSettings holds per-organisation CRM switches.
type CRMSettings struct {
	BaseModel
	OrganizationID         uuid.UUID  `gorm:"type:uuid;uniqueIndex;not null" json:"-"`
	OrganicTrackingEnabled bool       `gorm:"not null;default:false" json:"organic_tracking_enabled"`
	OrganicPipelineID      *uuid.UUID `gorm:"type:uuid" json:"organic_pipeline_id"`
}

func (CRMSettings) TableName() string { return "crm_settings" }

// CRMCampaignRule makes replies to a campaign open deals automatically.
type CRMCampaignRule struct {
	BaseModel
	OrganizationID uuid.UUID `gorm:"type:uuid;index;not null" json:"-"`
	CampaignID     uuid.UUID `gorm:"type:uuid;uniqueIndex;not null" json:"campaign_id"`
	AutoCreateDeal bool      `gorm:"not null;default:true" json:"auto_create_deal"`
	PipelineID     uuid.UUID `gorm:"type:uuid;not null" json:"pipeline_id"`
	StageID        uuid.UUID `gorm:"type:uuid;not null" json:"stage_id"`
}

func (CRMCampaignRule) TableName() string { return "crm_campaign_rules" }
