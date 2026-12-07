package ext_crm

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Pipeline represents a manual CRM sales/support pipeline scoped to an organization.
type Pipeline struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	OrgID     uuid.UUID `gorm:"type:uuid;index;not null" json:"org_id"`
	Name      string    `gorm:"size:120;not null" json:"name"`
	Currency  string    `gorm:"size:10;default:INR" json:"currency"`
	IsDefault bool      `gorm:"default:false" json:"is_default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Pipeline) TableName() string { return "ext_pipelines" }

// PipelineStage represents an ordered stage column inside a Pipeline.
type PipelineStage struct {
	ID         uint   `gorm:"primaryKey" json:"id"`
	PipelineID uint   `gorm:"index;not null" json:"pipeline_id"`
	Name       string `gorm:"size:80;not null" json:"name"`
	Color      string `gorm:"size:20;default:blue" json:"color"`
	Position   int    `gorm:"not null" json:"position"`
	IsWon      bool   `gorm:"default:false" json:"is_won"`
	IsLost     bool   `gorm:"default:false" json:"is_lost"`
}

func (PipelineStage) TableName() string { return "ext_pipeline_stages" }

// Deal represents a contact's deal in a pipeline stage with reply-state tracking.
type Deal struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	OrgID         uuid.UUID  `gorm:"type:uuid;index;not null" json:"org_id"`
	PipelineID    uint       `gorm:"index;not null" json:"pipeline_id"`
	StageID       uint       `gorm:"index;not null" json:"stage_id"`
	ContactID     uuid.UUID  `gorm:"type:uuid;index;not null" json:"contact_id"`
	CampaignID    *uuid.UUID `gorm:"type:uuid;index" json:"campaign_id,omitempty"`
	AssignedTo    *uuid.UUID `gorm:"type:uuid;index" json:"assigned_to,omitempty"`
	Title         string     `gorm:"size:200;not null" json:"title"`
	Value         float64    `gorm:"default:0" json:"value"`
	Status        string     `gorm:"size:20;default:open;index" json:"status"`
	ReplyState    string     `gorm:"size:32;default:pending_staff_reply;index" json:"reply_state"`
	Source        string     `gorm:"size:32;default:organic" json:"source"`
	Position      int        `gorm:"default:0" json:"position"`
	LastMessageAt *time.Time `json:"last_message_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (Deal) TableName() string { return "ext_deals" }

// CRMSettings stores per-organization CRM extension settings.
type CRMSettings struct {
	OrgID                 uuid.UUID `gorm:"type:uuid;primaryKey" json:"org_id"`
	OrganicTrackingEnabled bool     `gorm:"default:false" json:"organic_tracking_enabled"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

func (CRMSettings) TableName() string { return "ext_crm_settings" }

// CampaignCRMConfig stores per-campaign auto-create deal rules without modifying core models.
type CampaignCRMConfig struct {
	CampaignID     uuid.UUID `gorm:"type:uuid;primaryKey" json:"campaign_id"`
	OrgID          uuid.UUID `gorm:"type:uuid;index;not null" json:"org_id"`
	AutoCreateDeal bool      `gorm:"default:false" json:"auto_create_deal"`
	PipelineID     uint      `gorm:"not null" json:"pipeline_id"`
	StageID        uint      `gorm:"not null" json:"stage_id"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (CampaignCRMConfig) TableName() string { return "ext_campaign_crm_configs" }

// AutoMigrate creates all ext_crm tables and the partial unique index for open deals.
func AutoMigrate(db *gorm.DB) error {
	if err := db.AutoMigrate(
		&Pipeline{},
		&PipelineStage{},
		&Deal{},
		&CRMSettings{},
		&CampaignCRMConfig{},
	); err != nil {
		return err
	}
	return db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_ext_deals_one_open_per_contact
		ON ext_deals (org_id, pipeline_id, contact_id)
		WHERE status = 'open'`).Error
}
