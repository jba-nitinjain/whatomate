package handlers

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nikyjain/whatomate/internal/audit"
	"github.com/nikyjain/whatomate/internal/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"gorm.io/gorm"
)

// ChatbotSettingsResponse represents the response for chatbot settings
type ChatbotSettingsResponse struct {
	Enabled                      bool                     `json:"enabled"`
	GreetingMessage              string                   `json:"greeting_message"`
	GreetingButtons              []map[string]interface{} `json:"greeting_buttons"`
	FallbackMessage              string                   `json:"fallback_message"`
	FallbackButtons              []map[string]interface{} `json:"fallback_buttons"`
	SessionTimeoutMinutes        int                      `json:"session_timeout_minutes"`
	BusinessHoursEnabled         bool                     `json:"business_hours_enabled"`
	BusinessHours                []map[string]interface{} `json:"business_hours"`
	OutOfHoursMessage            string                   `json:"out_of_hours_message"`
	AllowAutomatedOutsideHours   bool                     `json:"allow_automated_outside_hours"`
	SkipTransferOutsideHours     bool                     `json:"skip_transfer_outside_hours"`
	MarkBotHandledAsRead         bool                     `json:"mark_bot_handled_as_read"`
	AllowAgentQueuePickup        bool                     `json:"allow_agent_queue_pickup"`
	AssignToSameAgent            bool                     `json:"assign_to_same_agent"`
	AgentCurrentConversationOnly bool                     `json:"agent_current_conversation_only"`
	AIEnabled                    bool                     `json:"ai_enabled"`
	AIProvider                   models.AIProvider        `json:"ai_provider"`
	AIModel                      string                   `json:"ai_model"`
	AIMaxTokens                  int                      `json:"ai_max_tokens"`
	AISystemPrompt               string                   `json:"ai_system_prompt"`
	// SLA Settings
	SLAEnabled             bool     `json:"sla_enabled"`
	SLAResponseMinutes     int      `json:"sla_response_minutes"`
	SLAResolutionMinutes   int      `json:"sla_resolution_minutes"`
	SLAEscalationMinutes   int      `json:"sla_escalation_minutes"`
	SLAAutoCloseHours      int      `json:"sla_auto_close_hours"`
	SLAAutoCloseMessage    string   `json:"sla_auto_close_message"`
	SLAWarningMessage      string   `json:"sla_warning_message"`
	SLAEscalationNotifyIDs []string `json:"sla_escalation_notify_ids"`
	// Client Inactivity Settings (Chatbot Only)
	ClientReminderEnabled  bool   `json:"client_reminder_enabled"`
	ClientReminderMinutes  int    `json:"client_reminder_minutes"`
	ClientReminderMessage  string `json:"client_reminder_message"`
	ClientAutoCloseMinutes int    `json:"client_auto_close_minutes"`
	ClientAutoCloseMessage string `json:"client_auto_close_message"`
}

// ChatbotStatsResponse represents chatbot statistics
type ChatbotStatsResponse struct {
	TotalSessions   int64 `json:"total_sessions"`
	ActiveSessions  int64 `json:"active_sessions"`
	MessagesHandled int64 `json:"messages_handled"`
	AIResponses     int64 `json:"ai_responses"`
	AgentTransfers  int64 `json:"agent_transfers"`
	KeywordsCount   int64 `json:"keywords_count"`
	FlowsCount      int64 `json:"flows_count"`
	AIContextsCount int64 `json:"ai_contexts_count"`
}

// KeywordRuleResponse represents a keyword rule for API response
type KeywordRuleResponse struct {
	ID              string              `json:"id"`
	Name            string              `json:"name"`
	Keywords        []string            `json:"keywords"`
	MatchType       models.MatchType    `json:"match_type"`
	ResponseType    models.ResponseType `json:"response_type"`
	ResponseContent json.RawMessage     `json:"response_content"`
	Priority        int                 `json:"priority"`
	Enabled         bool                `json:"enabled"`
	CreatedByName   string              `json:"created_by_name,omitempty"`
	UpdatedByName   string              `json:"updated_by_name,omitempty"`
	CreatedAt       string              `json:"created_at"`
	UpdatedAt       string              `json:"updated_at"`
}

// ChatbotFlowResponse represents a chatbot flow for API response
type ChatbotFlowResponse struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	WhatsAppAccount string   `json:"whatsapp_account"`
	Description     string   `json:"description"`
	TriggerKeywords []string `json:"trigger_keywords"`
	Enabled         bool     `json:"enabled"`
	StepsCount      int      `json:"steps_count"`
	CreatedAt       string   `json:"created_at"`
}

// AIContextResponse represents an AI context for API response
type AIContextResponse struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	ContextType     models.ContextType `json:"context_type"`
	TriggerKeywords []string           `json:"trigger_keywords"`
	StaticContent   string             `json:"static_content"`
	ApiConfig       models.JSONB       `json:"api_config,omitempty"`
	Enabled         bool               `json:"enabled"`
	Priority        int                `json:"priority"`
	CreatedByName   string             `json:"created_by_name,omitempty"`
	UpdatedByName   string             `json:"updated_by_name,omitempty"`
	CreatedAt       string             `json:"created_at"`
	UpdatedAt       string             `json:"updated_at"`
}

// GetChatbotSettings returns chatbot settings and stats
func (a *App) GetChatbotSettings(r *fastglue.Request) error {
	// Agents (transfers:read) read allow_agent_queue_pickup on the Agent Transfers screen.
	orgID, _, err := a.requireAnyPermission(r, permKey(models.ResourceSettingsChatbot, models.ActionRead), permKey(models.ResourceTransfers, models.ActionRead))
	if err != nil {
		return nil
	}

	// Get or create default settings
	var settings models.ChatbotSettings
	result := a.DB.Where("organization_id = ? AND whats_app_account = ?", orgID, "").First(&settings)
	if result.Error != nil {
		// Return default settings if none exist
		settings = models.ChatbotSettings{
			IsEnabled:          false,
			DefaultResponse:    "Hello! How can I help you today?",
			SessionTimeoutMins: 30,
			AI:                 models.AIConfig{Enabled: false},
		}
	}

	// Gather stats
	stats := a.getChatbotStats(orgID)

	// Convert button arrays
	greetingButtons := make([]map[string]any, 0)
	if settings.GreetingButtons != nil {
		for _, btn := range settings.GreetingButtons {
			if btnMap, ok := btn.(map[string]any); ok {
				greetingButtons = append(greetingButtons, btnMap)
			}
		}
	}

	fallbackButtons := make([]map[string]any, 0)
	if settings.FallbackButtons != nil {
		for _, btn := range settings.FallbackButtons {
			if btnMap, ok := btn.(map[string]any); ok {
				fallbackButtons = append(fallbackButtons, btnMap)
			}
		}
	}

	// Convert business hours array
	businessHours := make([]map[string]any, 0)
	if settings.BusinessHours.Hours != nil {
		for _, bh := range settings.BusinessHours.Hours {
			if bhMap, ok := bh.(map[string]any); ok {
				businessHours = append(businessHours, bhMap)
			}
		}
	}

	settingsResp := ChatbotSettingsResponse{
		Enabled:               settings.IsEnabled,
		GreetingMessage:       settings.DefaultResponse,
		GreetingButtons:       greetingButtons,
		FallbackMessage:       settings.FallbackMessage,
		FallbackButtons:       fallbackButtons,
		SessionTimeoutMinutes: settings.SessionTimeoutMins,
		// Business Hours
		BusinessHoursEnabled:       settings.BusinessHours.Enabled,
		BusinessHours:              businessHours,
		OutOfHoursMessage:          settings.BusinessHours.OutOfHoursMessage,
		AllowAutomatedOutsideHours: settings.BusinessHours.AllowAutomatedOutside,
		SkipTransferOutsideHours:   settings.BusinessHours.SkipTransferOutsideHours,
		MarkBotHandledAsRead:       settings.MarkBotHandledAsRead,
		// Agent Assignment
		AllowAgentQueuePickup:        settings.AgentAssignment.AllowQueuePickup,
		AssignToSameAgent:            settings.AgentAssignment.AssignToSameAgent,
		AgentCurrentConversationOnly: settings.AgentAssignment.CurrentConversationOnly,
		// AI
		AIEnabled:      settings.AI.Enabled,
		AIProvider:     settings.AI.Provider,
		AIModel:        settings.AI.Model,
		AIMaxTokens:    settings.AI.MaxTokens,
		AISystemPrompt: settings.AI.SystemPrompt,
		// SLA Settings
		SLAEnabled:             settings.SLA.Enabled,
		SLAResponseMinutes:     settings.SLA.ResponseMinutes,
		SLAResolutionMinutes:   settings.SLA.ResolutionMinutes,
		SLAEscalationMinutes:   settings.SLA.EscalationMinutes,
		SLAAutoCloseHours:      settings.SLA.AutoCloseHours,
		SLAAutoCloseMessage:    settings.SLA.AutoCloseMessage,
		SLAWarningMessage:      settings.SLA.WarningMessage,
		SLAEscalationNotifyIDs: settings.SLA.EscalationNotifyIDs,
		// Client Inactivity Settings
		ClientReminderEnabled:  settings.ClientInactivity.ReminderEnabled,
		ClientReminderMinutes:  settings.ClientInactivity.ReminderMinutes,
		ClientReminderMessage:  settings.ClientInactivity.ReminderMessage,
		ClientAutoCloseMinutes: settings.ClientInactivity.AutoCloseMinutes,
		ClientAutoCloseMessage: settings.ClientInactivity.AutoCloseMessage,
	}

	return r.SendEnvelope(map[string]any{
		"settings": settingsResp,
		"stats":    stats,
	})
}

// UpdateChatbotSettings updates chatbot settings
// chatbotMessagesSnapshot captures the fields shown on the Chatbot "Messages" tab.
func chatbotMessagesSnapshot(s *models.ChatbotSettings) map[string]any {
	return map[string]any{
		"enabled":                  s.IsEnabled,
		"greeting_message":         s.DefaultResponse,
		"greeting_buttons":         s.GreetingButtons,
		"fallback_message":         s.FallbackMessage,
		"fallback_buttons":         s.FallbackButtons,
		"session_timeout_minutes":  s.SessionTimeoutMins,
		"mark_bot_handled_as_read": s.MarkBotHandledAsRead,
	}
}

// chatbotAgentsSnapshot captures the fields shown on the Chatbot "Agents" tab.
func chatbotAgentsSnapshot(s *models.ChatbotSettings) map[string]any {
	return map[string]any{
		"allow_agent_queue_pickup":        s.AgentAssignment.AllowQueuePickup,
		"assign_to_same_agent":            s.AgentAssignment.AssignToSameAgent,
		"agent_current_conversation_only": s.AgentAssignment.CurrentConversationOnly,
	}
}

// chatbotHoursSnapshot captures the fields shown on the Chatbot "Business Hours" tab.
func chatbotHoursSnapshot(s *models.ChatbotSettings) map[string]any {
	return map[string]any{
		"business_hours_enabled":        s.BusinessHours.Enabled,
		"business_hours":                s.BusinessHours.Hours,
		"out_of_hours_message":          s.BusinessHours.OutOfHoursMessage,
		"allow_automated_outside_hours": s.BusinessHours.AllowAutomatedOutside,
		"skip_transfer_outside_hours":   s.BusinessHours.SkipTransferOutsideHours,
	}
}

// chatbotSLASnapshot captures the fields shown on the Chatbot "SLA" tab
// (SLA + Client Inactivity live on the same tab in the UI).
func chatbotSLASnapshot(s *models.ChatbotSettings) map[string]any {
	return map[string]any{
		"sla_enabled":               s.SLA.Enabled,
		"sla_response_minutes":      s.SLA.ResponseMinutes,
		"sla_resolution_minutes":    s.SLA.ResolutionMinutes,
		"sla_escalation_minutes":    s.SLA.EscalationMinutes,
		"sla_auto_close_hours":      s.SLA.AutoCloseHours,
		"sla_auto_close_message":    s.SLA.AutoCloseMessage,
		"sla_warning_message":       s.SLA.WarningMessage,
		"sla_escalation_notify_ids": s.SLA.EscalationNotifyIDs,
		"client_reminder_enabled":   s.ClientInactivity.ReminderEnabled,
		"client_reminder_minutes":   s.ClientInactivity.ReminderMinutes,
		"client_reminder_message":   s.ClientInactivity.ReminderMessage,
		"client_auto_close_minutes": s.ClientInactivity.AutoCloseMinutes,
		"client_auto_close_message": s.ClientInactivity.AutoCloseMessage,
	}
}

// chatbotAISnapshot captures the fields shown on the Chatbot "AI" tab.
// The API key is intentionally excluded — it's a secret, not a user-facing
// change the activity log should surface.
func chatbotAISnapshot(s *models.ChatbotSettings) map[string]any {
	return map[string]any{
		"ai_enabled":       s.AI.Enabled,
		"ai_provider":      s.AI.Provider,
		"ai_model":         s.AI.Model,
		"ai_max_tokens":    s.AI.MaxTokens,
		"ai_system_prompt": s.AI.SystemPrompt,
	}
}

func (a *App) UpdateChatbotSettings(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceSettingsChatbot, models.ActionWrite)
	if err != nil {
		return nil
	}

	var req struct {
		Enabled                      *bool                     `json:"enabled"`
		GreetingMessage              *string                   `json:"greeting_message"`
		GreetingButtons              *[]map[string]interface{} `json:"greeting_buttons"`
		FallbackMessage              *string                   `json:"fallback_message"`
		FallbackButtons              *[]map[string]interface{} `json:"fallback_buttons"`
		SessionTimeoutMinutes        *int                      `json:"session_timeout_minutes"`
		BusinessHoursEnabled         *bool                     `json:"business_hours_enabled"`
		BusinessHours                *[]map[string]interface{} `json:"business_hours"`
		OutOfHoursMessage            *string                   `json:"out_of_hours_message"`
		AllowAutomatedOutsideHours   *bool                     `json:"allow_automated_outside_hours"`
		SkipTransferOutsideHours     *bool                     `json:"skip_transfer_outside_hours"`
		MarkBotHandledAsRead         *bool                     `json:"mark_bot_handled_as_read"`
		AllowAgentQueuePickup        *bool                     `json:"allow_agent_queue_pickup"`
		AssignToSameAgent            *bool                     `json:"assign_to_same_agent"`
		AgentCurrentConversationOnly *bool                     `json:"agent_current_conversation_only"`
		AIEnabled                    *bool                     `json:"ai_enabled"`
		AIProvider                   *models.AIProvider        `json:"ai_provider"`
		AIAPIKey                     *string                   `json:"ai_api_key"`
		AIModel                      *string                   `json:"ai_model"`
		AIMaxTokens                  *int                      `json:"ai_max_tokens"`
		AISystemPrompt               *string                   `json:"ai_system_prompt"`
		// SLA Settings
		SLAEnabled             *bool     `json:"sla_enabled"`
		SLAResponseMinutes     *int      `json:"sla_response_minutes"`
		SLAResolutionMinutes   *int      `json:"sla_resolution_minutes"`
		SLAEscalationMinutes   *int      `json:"sla_escalation_minutes"`
		SLAAutoCloseHours      *int      `json:"sla_auto_close_hours"`
		SLAAutoCloseMessage    *string   `json:"sla_auto_close_message"`
		SLAWarningMessage      *string   `json:"sla_warning_message"`
		SLAEscalationNotifyIDs *[]string `json:"sla_escalation_notify_ids"`
		// Client Inactivity Settings
		ClientReminderEnabled  *bool   `json:"client_reminder_enabled"`
		ClientReminderMinutes  *int    `json:"client_reminder_minutes"`
		ClientReminderMessage  *string `json:"client_reminder_message"`
		ClientAutoCloseMinutes *int    `json:"client_auto_close_minutes"`
		ClientAutoCloseMessage *string `json:"client_auto_close_message"`
	}

	if err := json.Unmarshal(r.RequestCtx.PostBody(), &req); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid request body", nil, "")
	}

	// The greeting and fallback buttons go out as free-form interactive
	// messages, which silently fail to send if the combination is not one Meta
	// accepts. Reject at save time so the user sees why.
	for _, field := range []struct {
		label   string
		buttons *[]map[string]any
	}{
		{"greeting_buttons", req.GreetingButtons},
		{"fallback_buttons", req.FallbackButtons},
	} {
		if field.buttons == nil {
			continue
		}
		if err := validateInteractiveButtons(interactiveButtonsFromMaps(*field.buttons)); err != nil {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, field.label+": "+err.Error(), nil, "")
		}
	}

	// Get or create settings
	var settings models.ChatbotSettings
	isNew := false
	result := a.DB.Where("organization_id = ? AND whats_app_account = ?", orgID, "").First(&settings)
	if result.Error != nil {
		// Create new settings
		isNew = true
		settings = models.ChatbotSettings{
			BaseModel:      models.BaseModel{ID: uuid.New()},
			OrganizationID: orgID,
		}
	}

	// Snapshot each tab's state before mutation so we can compute per-tab
	// diffs for the activity log. LogAudit is a no-op when no fields changed.
	oldMessages := chatbotMessagesSnapshot(&settings)
	oldAgents := chatbotAgentsSnapshot(&settings)
	oldHours := chatbotHoursSnapshot(&settings)
	oldSLA := chatbotSLASnapshot(&settings)
	oldAI := chatbotAISnapshot(&settings)

	// Track which tabs the request touched so we only write audit entries
	// for tabs the user actually submitted.
	messagesTouched := req.Enabled != nil || req.GreetingMessage != nil ||
		req.GreetingButtons != nil || req.FallbackMessage != nil ||
		req.FallbackButtons != nil || req.SessionTimeoutMinutes != nil ||
		req.MarkBotHandledAsRead != nil
	agentsTouched := req.AllowAgentQueuePickup != nil || req.AssignToSameAgent != nil ||
		req.AgentCurrentConversationOnly != nil
	hoursTouched := req.BusinessHoursEnabled != nil || req.BusinessHours != nil ||
		req.OutOfHoursMessage != nil || req.AllowAutomatedOutsideHours != nil ||
		req.SkipTransferOutsideHours != nil
	slaTouched := req.SLAEnabled != nil || req.SLAResponseMinutes != nil ||
		req.SLAResolutionMinutes != nil || req.SLAEscalationMinutes != nil ||
		req.SLAAutoCloseHours != nil || req.SLAAutoCloseMessage != nil ||
		req.SLAWarningMessage != nil || req.SLAEscalationNotifyIDs != nil ||
		req.ClientReminderEnabled != nil || req.ClientReminderMinutes != nil ||
		req.ClientReminderMessage != nil || req.ClientAutoCloseMinutes != nil ||
		req.ClientAutoCloseMessage != nil
	aiTouched := req.AIEnabled != nil || req.AIProvider != nil || req.AIAPIKey != nil ||
		req.AIModel != nil || req.AIMaxTokens != nil || req.AISystemPrompt != nil

	// Update fields if provided
	if req.Enabled != nil {
		settings.IsEnabled = *req.Enabled
	}
	if req.GreetingMessage != nil {
		settings.DefaultResponse = *req.GreetingMessage
	}
	if req.GreetingButtons != nil {
		buttons := make([]any, len(*req.GreetingButtons))
		for i, btn := range *req.GreetingButtons {
			buttons[i] = btn
		}
		settings.GreetingButtons = buttons
	}
	if req.FallbackMessage != nil {
		settings.FallbackMessage = *req.FallbackMessage
	}
	if req.FallbackButtons != nil {
		buttons := make([]any, len(*req.FallbackButtons))
		for i, btn := range *req.FallbackButtons {
			buttons[i] = btn
		}
		settings.FallbackButtons = buttons
	}
	if req.SessionTimeoutMinutes != nil {
		settings.SessionTimeoutMins = *req.SessionTimeoutMinutes
	}
	// Business Hours
	if req.BusinessHoursEnabled != nil {
		settings.BusinessHours.Enabled = *req.BusinessHoursEnabled
	}
	if req.BusinessHours != nil {
		hours := make([]any, len(*req.BusinessHours))
		for i, bh := range *req.BusinessHours {
			hours[i] = bh
		}
		settings.BusinessHours.Hours = hours
	}
	if req.OutOfHoursMessage != nil {
		settings.BusinessHours.OutOfHoursMessage = *req.OutOfHoursMessage
	}
	if req.AllowAutomatedOutsideHours != nil {
		settings.BusinessHours.AllowAutomatedOutside = *req.AllowAutomatedOutsideHours
	}
	if req.SkipTransferOutsideHours != nil {
		settings.BusinessHours.SkipTransferOutsideHours = *req.SkipTransferOutsideHours
	}
	if req.MarkBotHandledAsRead != nil {
		settings.MarkBotHandledAsRead = *req.MarkBotHandledAsRead
	}

	// Agent Assignment
	if req.AllowAgentQueuePickup != nil {
		settings.AgentAssignment.AllowQueuePickup = *req.AllowAgentQueuePickup
	}
	if req.AssignToSameAgent != nil {
		settings.AgentAssignment.AssignToSameAgent = *req.AssignToSameAgent
	}
	if req.AgentCurrentConversationOnly != nil {
		settings.AgentAssignment.CurrentConversationOnly = *req.AgentCurrentConversationOnly
	}

	// AI Settings
	if req.AIEnabled != nil {
		settings.AI.Enabled = *req.AIEnabled
	}
	if req.AIProvider != nil {
		settings.AI.Provider = *req.AIProvider
	}
	if req.AIAPIKey != nil && *req.AIAPIKey != "" {
		settings.AI.APIKey = *req.AIAPIKey
	}
	if req.AIModel != nil {
		settings.AI.Model = *req.AIModel
	}
	if req.AIMaxTokens != nil {
		settings.AI.MaxTokens = *req.AIMaxTokens
	}
	if req.AISystemPrompt != nil {
		settings.AI.SystemPrompt = *req.AISystemPrompt
	}

	// SLA Settings
	if req.SLAEnabled != nil {
		settings.SLA.Enabled = *req.SLAEnabled
	}
	if req.SLAResponseMinutes != nil {
		settings.SLA.ResponseMinutes = *req.SLAResponseMinutes
	}
	if req.SLAResolutionMinutes != nil {
		settings.SLA.ResolutionMinutes = *req.SLAResolutionMinutes
	}
	if req.SLAEscalationMinutes != nil {
		settings.SLA.EscalationMinutes = *req.SLAEscalationMinutes
	}
	if req.SLAAutoCloseHours != nil {
		settings.SLA.AutoCloseHours = *req.SLAAutoCloseHours
	}
	if req.SLAAutoCloseMessage != nil {
		settings.SLA.AutoCloseMessage = *req.SLAAutoCloseMessage
	}
	if req.SLAWarningMessage != nil {
		settings.SLA.WarningMessage = *req.SLAWarningMessage
	}
	if req.SLAEscalationNotifyIDs != nil {
		settings.SLA.EscalationNotifyIDs = *req.SLAEscalationNotifyIDs
	}

	// Client Inactivity Settings
	if req.ClientReminderEnabled != nil {
		settings.ClientInactivity.ReminderEnabled = *req.ClientReminderEnabled
	}
	if req.ClientReminderMinutes != nil {
		settings.ClientInactivity.ReminderMinutes = *req.ClientReminderMinutes
	}
	if req.ClientReminderMessage != nil {
		settings.ClientInactivity.ReminderMessage = *req.ClientReminderMessage
	}
	if req.ClientAutoCloseMinutes != nil {
		settings.ClientInactivity.AutoCloseMinutes = *req.ClientAutoCloseMinutes
	}
	if req.ClientAutoCloseMessage != nil {
		settings.ClientInactivity.AutoCloseMessage = *req.ClientAutoCloseMessage
	}

	if err := a.DB.Save(&settings).Error; err != nil {
		a.Log.Error("Failed to save settings", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to save settings", nil, "")
	}

	// GORM skips false (zero-value) bool fields on INSERT when the column has
	// a database default of true, so the DB default wins. After creating the
	// row we explicitly set any default:true bool columns that were requested
	// as false.
	if isNew {
		zeroOverrides := map[string]any{}
		if req.AllowAutomatedOutsideHours != nil && !*req.AllowAutomatedOutsideHours {
			zeroOverrides["allow_automated_outside_hours"] = false
		}
		if req.AllowAgentQueuePickup != nil && !*req.AllowAgentQueuePickup {
			zeroOverrides["allow_agent_queue_pickup"] = false
		}
		if req.AssignToSameAgent != nil && !*req.AssignToSameAgent {
			zeroOverrides["assign_to_same_agent"] = false
		}
		if len(zeroOverrides) > 0 {
			if err := a.DB.Model(&settings).Updates(zeroOverrides).Error; err != nil {
				a.Log.Error("Failed to save settings", "error", err)
				return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to save settings", nil, "")
			}
		}
	}

	// Invalidate caches
	a.InvalidateChatbotSettingsCache(orgID)
	a.InvalidateSLASettingsCache() // SLA settings are part of chatbot settings

	// Emit per-tab audit entries. LogAudit is a no-op when no fields changed.
	userName := audit.GetUserName(a.DB, userID)
	if messagesTouched {
		audit.LogAudit(a.DB, orgID, userID, userName,
			models.ResourceSettingsChatbotMessages, orgID, models.AuditActionUpdated,
			oldMessages, chatbotMessagesSnapshot(&settings))
	}
	if agentsTouched {
		audit.LogAudit(a.DB, orgID, userID, userName,
			models.ResourceSettingsChatbotAgents, orgID, models.AuditActionUpdated,
			oldAgents, chatbotAgentsSnapshot(&settings))
	}
	if hoursTouched {
		audit.LogAudit(a.DB, orgID, userID, userName,
			models.ResourceSettingsChatbotHours, orgID, models.AuditActionUpdated,
			oldHours, chatbotHoursSnapshot(&settings))
	}
	if slaTouched {
		audit.LogAudit(a.DB, orgID, userID, userName,
			models.ResourceSettingsChatbotSLA, orgID, models.AuditActionUpdated,
			oldSLA, chatbotSLASnapshot(&settings))
	}
	if aiTouched {
		audit.LogAudit(a.DB, orgID, userID, userName,
			models.ResourceSettingsChatbotAI, orgID, models.AuditActionUpdated,
			oldAI, chatbotAISnapshot(&settings))
	}

	return r.SendEnvelope(map[string]any{
		"message": "Settings updated successfully",
	})
}

// ListKeywordRules lists all keyword rules for the organization
func (a *App) ListKeywordRules(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceChatbotKeywords, models.ActionRead)
	if err != nil {
		return nil
	}

	pg := parsePagination(r)
	search := string(r.RequestCtx.QueryArgs().Peek("search"))

	query := a.DB.Model(&models.KeywordRule{}).Where("organization_id = ?", orgID)

	// Apply search filter - search by name or keywords
	if search != "" {
		searchPattern := "%" + search + "%"
		// Search in name (case-insensitive) or in keywords JSONB array
		query = query.Where("name ILIKE ? OR keywords::text ILIKE ?", searchPattern, searchPattern)
	}

	var total int64
	query.Count(&total)

	var rules []models.KeywordRule
	if err := pg.Apply(query.Preload("CreatedBy").Preload("UpdatedBy").Order("priority DESC, created_at DESC")).
		Find(&rules).Error; err != nil {
		a.Log.Error("Failed to fetch keyword rules", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to fetch keyword rules", nil, "")
	}

	response := make([]KeywordRuleResponse, len(rules))
	for i, rule := range rules {
		responseContent, _ := json.Marshal(rule.ResponseContent)
		resp := KeywordRuleResponse{
			ID:              rule.ID.String(),
			Name:            rule.Name,
			Keywords:        rule.Keywords,
			MatchType:       rule.MatchType,
			ResponseType:    rule.ResponseType,
			ResponseContent: responseContent,
			Priority:        rule.Priority,
			Enabled:         rule.IsEnabled,
			CreatedAt:       rule.CreatedAt.Format(time.RFC3339),
			UpdatedAt:       rule.UpdatedAt.Format(time.RFC3339),
		}
		if rule.CreatedBy != nil {
			resp.CreatedByName = rule.CreatedBy.FullName
		}
		if rule.UpdatedBy != nil {
			resp.UpdatedByName = rule.UpdatedBy.FullName
		}
		response[i] = resp
	}

	return r.SendEnvelope(listEnvelope("rules", response, total, pg))
}

// CreateKeywordRule creates a new keyword rule
func (a *App) CreateKeywordRule(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceChatbotKeywords, models.ActionWrite)
	if err != nil {
		return nil
	}

	var req struct {
		Name            string              `json:"name"`
		Keywords        []string            `json:"keywords"`
		MatchType       models.MatchType    `json:"match_type"`
		ResponseType    models.ResponseType `json:"response_type"`
		ResponseContent map[string]any      `json:"response_content"`
		Priority        int                 `json:"priority"`
		Enabled         *bool               `json:"enabled"`
	}

	if err := json.Unmarshal(r.RequestCtx.PostBody(), &req); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid request body", nil, "")
	}

	if len(req.Keywords) == 0 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "At least one keyword is required", nil, "")
	}

	// Set defaults
	if req.MatchType == "" {
		req.MatchType = models.MatchTypeContains
	}
	if req.ResponseType == "" {
		req.ResponseType = models.ResponseTypeText
	}
	if req.Name == "" {
		req.Name = req.Keywords[0]
	}

	// Omitted "enabled" keeps the model default of true; false is honoured.
	isEnabled := boolOrTrue(req.Enabled)

	rule := models.KeywordRule{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  orgID,
		Name:            req.Name,
		Keywords:        req.Keywords,
		MatchType:       req.MatchType,
		ResponseType:    req.ResponseType,
		ResponseContent: models.JSONB(req.ResponseContent),
		Priority:        req.Priority,
		IsEnabled:       isEnabled,
		CreatedByID:     &userID,
		UpdatedByID:     &userID,
	}

	if err := createWithFlag(a.DB, &rule, "is_enabled", isEnabled); err != nil {
		a.Log.Error("Failed to create keyword rule", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create keyword rule", nil, "")
	}
	rule.IsEnabled = isEnabled

	// Invalidate cache
	a.InvalidateKeywordRulesCache(orgID)

	a.logAudit(orgID, userID, "keyword_rule", rule.ID, models.AuditActionCreated, nil, &rule)

	return r.SendEnvelope(map[string]any{
		"id":      rule.ID.String(),
		"message": "Keyword rule created successfully",
	})
}

// GetKeywordRule gets a single keyword rule
func (a *App) GetKeywordRule(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceChatbotKeywords, models.ActionRead)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "rule")
	if err != nil {
		return nil
	}

	var rule models.KeywordRule
	if err := a.DB.Where("id = ? AND organization_id = ?", id, orgID).
		Preload("CreatedBy").Preload("UpdatedBy").
		First(&rule).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, "Keyword rule not found", nil, "")
	}

	responseContent, _ := json.Marshal(rule.ResponseContent)
	response := KeywordRuleResponse{
		ID:              rule.ID.String(),
		Name:            rule.Name,
		Keywords:        rule.Keywords,
		MatchType:       rule.MatchType,
		ResponseType:    rule.ResponseType,
		ResponseContent: responseContent,
		Priority:        rule.Priority,
		Enabled:         rule.IsEnabled,
		CreatedAt:       rule.CreatedAt.Format(time.RFC3339),
		UpdatedAt:       rule.UpdatedAt.Format(time.RFC3339),
	}
	if rule.CreatedBy != nil {
		response.CreatedByName = rule.CreatedBy.FullName
	}
	if rule.UpdatedBy != nil {
		response.UpdatedByName = rule.UpdatedBy.FullName
	}

	return r.SendEnvelope(response)
}

// UpdateKeywordRule updates a keyword rule
func (a *App) UpdateKeywordRule(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceChatbotKeywords, models.ActionWrite)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "rule")
	if err != nil {
		return nil
	}

	rule, err := findByIDAndOrg[models.KeywordRule](a.DB, r, id, orgID, "Keyword rule")
	if err != nil {
		return nil
	}

	// Capture old state for audit
	oldRule := *rule

	var req struct {
		Name            *string                `json:"name"`
		Keywords        []string               `json:"keywords"`
		MatchType       *models.MatchType      `json:"match_type"`
		ResponseType    *models.ResponseType   `json:"response_type"`
		ResponseContent map[string]interface{} `json:"response_content"`
		Priority        *int                   `json:"priority"`
		Enabled         *bool                  `json:"enabled"`
	}

	if err := json.Unmarshal(r.RequestCtx.PostBody(), &req); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid request body", nil, "")
	}

	// Update fields if provided
	if req.Name != nil {
		rule.Name = *req.Name
	}
	if len(req.Keywords) > 0 {
		rule.Keywords = req.Keywords
	}
	if req.MatchType != nil {
		rule.MatchType = *req.MatchType
	}
	if req.ResponseType != nil {
		rule.ResponseType = *req.ResponseType
	}
	if req.ResponseContent != nil {
		rule.ResponseContent = models.JSONB(req.ResponseContent)
	}
	if req.Priority != nil {
		rule.Priority = *req.Priority
	}
	if req.Enabled != nil {
		rule.IsEnabled = *req.Enabled
	}
	rule.UpdatedByID = &userID

	if err := a.DB.Save(rule).Error; err != nil {
		a.Log.Error("Failed to update keyword rule", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to update keyword rule", nil, "")
	}

	// Invalidate cache
	a.InvalidateKeywordRulesCache(orgID)

	a.logAudit(orgID, userID, "keyword_rule", rule.ID, models.AuditActionUpdated, &oldRule, rule)

	return r.SendEnvelope(map[string]any{
		"message": "Keyword rule updated successfully",
	})
}

// DeleteKeywordRule deletes a keyword rule
func (a *App) DeleteKeywordRule(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceChatbotKeywords, models.ActionDelete)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "rule")
	if err != nil {
		return nil
	}

	// Load the rule before deleting for audit
	var rule models.KeywordRule
	if err := a.DB.Where("id = ? AND organization_id = ?", id, orgID).First(&rule).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, "Keyword rule not found", nil, "")
	}

	if err := a.DB.Delete(&rule).Error; err != nil {
		a.Log.Error("Failed to delete keyword rule", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to delete keyword rule", nil, "")
	}

	// Invalidate cache
	a.InvalidateKeywordRulesCache(orgID)

	a.logAudit(orgID, userID, "keyword_rule", id, models.AuditActionDeleted, &rule, nil)

	return r.SendEnvelope(map[string]any{
		"message": "Keyword rule deleted successfully",
	})
}

// ListChatbotFlows lists all chatbot flows
func (a *App) ListChatbotFlows(r *fastglue.Request) error {
	orgID, userID, err := a.getOrgAndUserID(r)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusUnauthorized, "Unauthorized", nil, "")
	}

	if !a.HasPermission(userID, models.ResourceFlowsChatbot, models.ActionRead, orgID) {
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, "Permission denied", nil, "")
	}

	pg := parsePagination(r)
	search := string(r.RequestCtx.QueryArgs().Peek("search"))

	query := a.DB.Model(&models.ChatbotFlow{}).Where("organization_id = ?", orgID)

	// Apply search filter - search by name, description, or trigger keywords
	if search != "" {
		searchPattern := "%" + search + "%"
		query = query.Where("name ILIKE ? OR description ILIKE ? OR trigger_keywords::text ILIKE ?", searchPattern, searchPattern, searchPattern)
	}

	var total int64
	query.Count(&total)

	var flows []models.ChatbotFlow
	if err := pg.Apply(query.Preload("Steps").Order("created_at DESC")).
		Find(&flows).Error; err != nil {
		a.Log.Error("Failed to fetch flows", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to fetch flows", nil, "")
	}

	response := make([]ChatbotFlowResponse, len(flows))
	for i, flow := range flows {
		response[i] = ChatbotFlowResponse{
			ID:              flow.ID.String(),
			Name:            flow.Name,
			WhatsAppAccount: flow.WhatsAppAccount,
			Description:     flow.Description,
			TriggerKeywords: flow.TriggerKeywords,
			Enabled:         flow.IsEnabled,
			StepsCount:      len(flow.Steps),
			CreatedAt:       flow.CreatedAt.Format(time.RFC3339),
		}
	}

	return r.SendEnvelope(listEnvelope("flows", response, total, pg))
}

// FlowStepRequest represents a step in a flow creation/update request
type FlowStepRequest struct {
	StepName        string              `json:"step_name"`
	StepOrder       int                 `json:"step_order"`
	Message         string              `json:"message"`
	MessageType     models.FlowStepType `json:"message_type"`
	InputType       models.InputType    `json:"input_type"`
	InputConfig     map[string]any      `json:"input_config"`
	ApiConfig       map[string]any      `json:"api_config"`
	Buttons         []map[string]any    `json:"buttons"`
	TransferConfig  map[string]any      `json:"transfer_config"`
	ValidationRegex string              `json:"validation_regex"`
	ValidationError string              `json:"validation_error"`
	StoreAs         string              `json:"store_as"`
	NextStep        string              `json:"next_step"`
	ConditionalNext map[string]any      `json:"conditional_next"`
	SkipCondition   string              `json:"skip_condition"`
	RetryOnInvalid  bool                `json:"retry_on_invalid"`
	MaxRetries      int                 `json:"max_retries"`
}

func (a *App) validateChatbotFlowRequest(orgID uuid.UUID, accountName string, steps []FlowStepRequest) error {
	if err := a.validateChatbotFlowAccount(orgID, strings.TrimSpace(accountName)); err != nil {
		return err
	}
	return validateChatbotFlowSteps(steps)
}

func (a *App) validateChatbotFlowAccount(orgID uuid.UUID, accountName string) error {
	if accountName == "" {
		return nil
	}
	var count int64
	if err := a.DB.Model(&models.WhatsAppAccount{}).
		Where("organization_id = ? AND name = ?", orgID, accountName).
		Count(&count).Error; err != nil {
		return fmt.Errorf("failed to validate WhatsApp account")
	}
	if count == 0 {
		return fmt.Errorf("WhatsApp account is invalid")
	}
	return nil
}

func validateChatbotFlowSteps(steps []FlowStepRequest) error {
	stepNames := make(map[string]bool, len(steps))
	for i, step := range steps {
		stepName := strings.TrimSpace(step.StepName)
		if stepName == "" {
			return fmt.Errorf("step %d name is required", i+1)
		}
		if stepNames[stepName] {
			return fmt.Errorf("duplicate step name %q", stepName)
		}
		stepNames[stepName] = true
		if strings.TrimSpace(step.Message) == "" && step.MessageType != models.FlowStepTypeTransfer {
			return fmt.Errorf("step %q message is required", stepName)
		}
		if step.ValidationRegex != "" {
			if _, err := regexp.Compile(step.ValidationRegex); err != nil {
				return fmt.Errorf("step %q has invalid validation regex", stepName)
			}
		}
		if step.MaxRetries < 0 || step.MaxRetries > 10 {
			return fmt.Errorf("step %q max_retries must be between 0 and 10", stepName)
		}
		if step.MessageType == models.FlowStepTypeButtons {
			replyMode := getInteractiveReplyMode(models.JSONB(step.InputConfig), len(step.Buttons))
			if replyMode == "button" && len(step.Buttons) > 3 {
				return fmt.Errorf("step %q reply buttons are limited to 3 options", stepName)
			}
			if replyMode == "list" && len(step.Buttons) > 10 {
				return fmt.Errorf("step %q list replies are limited to 10 rows", stepName)
			}
		}
	}
	isTerminalTarget := func(t string) bool { return t == "__complete__" || t == "__end__" }
	for _, step := range steps {
		if step.NextStep != "" && !isTerminalTarget(step.NextStep) && !stepNames[step.NextStep] {
			return fmt.Errorf("step %q points to unknown next_step %q", step.StepName, step.NextStep)
		}
		for _, rawTarget := range step.ConditionalNext {
			target, ok := rawTarget.(string)
			if !ok || target == "" || target == "__default__" || isTerminalTarget(target) {
				continue
			}
			if !stepNames[target] {
				return fmt.Errorf("step %q points to unknown conditional target %q", step.StepName, target)
			}
		}
	}
	return nil
}

// validateInitialRichMessage checks the initial message's reply buttons and their
// routing targets. Terminal sentinels and existing step names are valid targets.
func validateInitialRichMessage(buttons []interface{}, conditional map[string]interface{}, steps []FlowStepRequest) error {
	if len(buttons) == 0 {
		return nil
	}
	if len(buttons) > 3 {
		return fmt.Errorf("the initial message allows at most 3 buttons")
	}
	names := make(map[string]bool, len(steps))
	for _, s := range steps {
		names[strings.TrimSpace(s.StepName)] = true
	}
	for _, raw := range conditional {
		target, ok := raw.(string)
		if !ok || target == "" || target == "__default__" || target == "__complete__" || target == "__end__" {
			continue
		}
		if len(steps) > 0 && !names[target] {
			return fmt.Errorf("initial message button routes to unknown step %q", target)
		}
	}
	return nil
}

// CreateChatbotFlow creates a new chatbot flow
func (a *App) CreateChatbotFlow(r *fastglue.Request) error {
	orgID, userID, err := a.getOrgAndUserID(r)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusUnauthorized, "Unauthorized", nil, "")
	}

	if !a.HasPermission(userID, models.ResourceFlowsChatbot, models.ActionWrite, orgID) {
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, "Permission denied", nil, "")
	}

	var req struct {
		Name              string                 `json:"name"`
		WhatsAppAccount   string                 `json:"whatsapp_account"`
		Description       string                 `json:"description"`
		TriggerKeywords   []string               `json:"trigger_keywords"`
		InitialMessage    string                 `json:"initial_message"`
		CompletionMessage string                 `json:"completion_message"`
		OnCompleteAction  string                 `json:"on_complete_action"`
		CompletionConfig  map[string]interface{} `json:"completion_config"`
		PanelConfig       map[string]interface{} `json:"panel_config"`
		CanvasLayout      map[string]interface{} `json:"canvas_layout"`
		Enabled           *bool                  `json:"enabled"`
		Steps             []FlowStepRequest      `json:"steps"`

		InitialMediaType       string                 `json:"initial_media_type"`
		InitialMediaURL        string                 `json:"initial_media_url"`
		InitialButtons         []interface{}          `json:"initial_buttons"`
		InitialConditionalNext map[string]interface{} `json:"initial_conditional_next"`
		InitialStoreAs         string                 `json:"initial_store_as"`
	}

	if err := json.Unmarshal(r.RequestCtx.PostBody(), &req); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid request body", nil, "")
	}

	if req.Name == "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Name is required", nil, "")
	}
	if err := a.validateChatbotFlowRequest(orgID, req.WhatsAppAccount, req.Steps); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
	}
	if err := validateInitialRichMessage(req.InitialButtons, req.InitialConditionalNext, req.Steps); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
	}

	// Pointer so an omitted "enabled" keeps the model default of true.
	isEnabled := boolOrTrue(req.Enabled)

	// Use transaction for flow + steps
	tx := a.DB.Begin()

	flowID := uuid.New()
	flow := models.ChatbotFlow{
		BaseModel:         models.BaseModel{ID: flowID},
		OrganizationID:    orgID,
		WhatsAppAccount:   strings.TrimSpace(req.WhatsAppAccount),
		Name:              req.Name,
		Description:       req.Description,
		TriggerKeywords:   req.TriggerKeywords,
		InitialMessage:    req.InitialMessage,
		CompletionMessage: req.CompletionMessage,
		OnCompleteAction:  req.OnCompleteAction,
		CompletionConfig:  models.JSONB(req.CompletionConfig),
		PanelConfig:       models.JSONB(req.PanelConfig),
		CanvasLayout:      models.JSONB(req.CanvasLayout),
		IsEnabled:         isEnabled,
		CreatedByID:       &userID,
		UpdatedByID:       &userID,

		InitialMediaType:       strings.TrimSpace(req.InitialMediaType),
		InitialMediaURL:        strings.TrimSpace(req.InitialMediaURL),
		InitialButtons:         models.JSONBArray(req.InitialButtons),
		InitialConditionalNext: models.JSONB(req.InitialConditionalNext),
		InitialStoreAs:         strings.TrimSpace(req.InitialStoreAs),
	}

	// GORM turns a false IsEnabled into the column default (true) on insert;
	// createWithFlag keeps a disabled flow disabled inside this transaction.
	if err := createWithFlag(tx, &flow, "is_enabled", isEnabled); err != nil {
		tx.Rollback()
		a.Log.Error("Failed to create flow", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create flow", nil, "")
	}
	flow.IsEnabled = isEnabled

	// Create steps
	for i, stepReq := range req.Steps {
		// Convert buttons to JSONBArray
		var buttons models.JSONBArray
		for _, btn := range stepReq.Buttons {
			buttons = append(buttons, btn)
		}

		step := models.ChatbotFlowStep{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			FlowID:          flowID,
			StepName:        stepReq.StepName,
			StepOrder:       i + 1,
			Message:         stepReq.Message,
			MessageType:     stepReq.MessageType,
			InputType:       stepReq.InputType,
			InputConfig:     models.JSONB(stepReq.InputConfig),
			ApiConfig:       models.JSONB(stepReq.ApiConfig),
			Buttons:         buttons,
			TransferConfig:  models.JSONB(stepReq.TransferConfig),
			ValidationRegex: stepReq.ValidationRegex,
			ValidationError: stepReq.ValidationError,
			StoreAs:         stepReq.StoreAs,
			NextStep:        stepReq.NextStep,
			ConditionalNext: models.JSONB(stepReq.ConditionalNext),
			SkipCondition:   stepReq.SkipCondition,
			RetryOnInvalid:  stepReq.RetryOnInvalid,
			MaxRetries:      stepReq.MaxRetries,
		}
		if step.MessageType == "" {
			step.MessageType = models.FlowStepTypeText
		}
		if step.MaxRetries == 0 {
			step.MaxRetries = 3
		}
		if err := tx.Create(&step).Error; err != nil {
			tx.Rollback()
			a.Log.Error("Failed to create flow step", "error", err)
			return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create flow step", nil, "")
		}
	}

	if err := tx.Commit().Error; err != nil {
		a.Log.Error("Failed to commit flow create", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create flow", nil, "")
	}

	// Invalidate cache
	a.InvalidateChatbotFlowsCache(orgID)

	a.logAudit(orgID, userID,
		"chatbot_flow", flow.ID, models.AuditActionCreated, nil, &flow)

	return r.SendEnvelope(map[string]any{
		"id":      flow.ID.String(),
		"message": "Flow created successfully",
	})
}

// GetChatbotFlow gets a single chatbot flow with steps
func (a *App) GetChatbotFlow(r *fastglue.Request) error {
	orgID, userID, err := a.getOrgAndUserID(r)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusUnauthorized, "Unauthorized", nil, "")
	}

	if !a.HasPermission(userID, models.ResourceFlowsChatbot, models.ActionRead, orgID) {
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, "Permission denied", nil, "")
	}

	id, err := parsePathUUID(r, "id", "flow")
	if err != nil {
		return nil
	}

	var flow models.ChatbotFlow
	if err := a.DB.Where("id = ? AND organization_id = ?", id, orgID).
		Preload("Steps", func(db *gorm.DB) *gorm.DB {
			return db.Order("step_order ASC")
		}).
		Preload("CreatedBy").Preload("UpdatedBy").
		First(&flow).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, "Flow not found", nil, "")
	}

	return r.SendEnvelope(flow)
}

// UpdateChatbotFlow updates a chatbot flow
func (a *App) UpdateChatbotFlow(r *fastglue.Request) error {
	orgID, userID, err := a.getOrgAndUserID(r)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusUnauthorized, "Unauthorized", nil, "")
	}

	if !a.HasPermission(userID, models.ResourceFlowsChatbot, models.ActionWrite, orgID) {
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, "Permission denied", nil, "")
	}

	id, err := parsePathUUID(r, "id", "flow")
	if err != nil {
		return nil
	}

	flow, err := findByIDAndOrg[models.ChatbotFlow](a.DB.Preload("Steps"), r, id, orgID, "Flow")
	if err != nil {
		return nil
	}

	oldFlow := *flow // value copy for audit

	var req struct {
		Name              *string                `json:"name"`
		WhatsAppAccount   *string                `json:"whatsapp_account"`
		Description       *string                `json:"description"`
		TriggerKeywords   *[]string              `json:"trigger_keywords"`
		InitialMessage    *string                `json:"initial_message"`
		CompletionMessage *string                `json:"completion_message"`
		OnCompleteAction  *string                `json:"on_complete_action"`
		CompletionConfig  map[string]interface{} `json:"completion_config"`
		PanelConfig       map[string]interface{} `json:"panel_config"`
		CanvasLayout      map[string]interface{} `json:"canvas_layout"`
		Enabled           *bool                  `json:"enabled"`
		Steps             *[]FlowStepRequest     `json:"steps"`

		InitialMediaType       *string                `json:"initial_media_type"`
		InitialMediaURL        *string                `json:"initial_media_url"`
		InitialButtons         *[]interface{}         `json:"initial_buttons"`
		InitialConditionalNext map[string]interface{} `json:"initial_conditional_next"`
		InitialStoreAs         *string                `json:"initial_store_as"`
	}

	if err := json.Unmarshal(r.RequestCtx.PostBody(), &req); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid request body", nil, "")
	}

	if req.InitialButtons != nil {
		var steps []FlowStepRequest
		if req.Steps != nil {
			steps = *req.Steps
		}
		if err := validateInitialRichMessage(*req.InitialButtons, req.InitialConditionalNext, steps); err != nil {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
		}
	}

	tx := a.DB.Begin()

	if req.Name != nil {
		flow.Name = *req.Name
	}
	if req.WhatsAppAccount != nil {
		accountName := strings.TrimSpace(*req.WhatsAppAccount)
		if err := a.validateChatbotFlowAccount(orgID, accountName); err != nil {
			tx.Rollback()
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
		}
		flow.WhatsAppAccount = accountName
	}
	if req.Description != nil {
		flow.Description = *req.Description
	}
	if req.TriggerKeywords != nil {
		flow.TriggerKeywords = *req.TriggerKeywords
	}
	if req.InitialMessage != nil {
		flow.InitialMessage = *req.InitialMessage
	}
	if req.CompletionMessage != nil {
		flow.CompletionMessage = *req.CompletionMessage
	}
	if req.OnCompleteAction != nil {
		flow.OnCompleteAction = *req.OnCompleteAction
	}
	if req.CompletionConfig != nil {
		flow.CompletionConfig = models.JSONB(req.CompletionConfig)
	}
	if req.PanelConfig != nil {
		flow.PanelConfig = models.JSONB(req.PanelConfig)
	}
	if req.CanvasLayout != nil {
		flow.CanvasLayout = models.JSONB(req.CanvasLayout)
	}
	if req.Enabled != nil {
		flow.IsEnabled = *req.Enabled
	}
	if req.InitialMediaType != nil {
		flow.InitialMediaType = strings.TrimSpace(*req.InitialMediaType)
	}
	if req.InitialMediaURL != nil {
		flow.InitialMediaURL = strings.TrimSpace(*req.InitialMediaURL)
	}
	if req.InitialButtons != nil {
		flow.InitialButtons = models.JSONBArray(*req.InitialButtons)
	}
	if req.InitialConditionalNext != nil {
		flow.InitialConditionalNext = models.JSONB(req.InitialConditionalNext)
	}
	if req.InitialStoreAs != nil {
		flow.InitialStoreAs = strings.TrimSpace(*req.InitialStoreAs)
	}
	flow.UpdatedByID = &userID

	if err := tx.Save(flow).Error; err != nil {
		tx.Rollback()
		a.Log.Error("Failed to update flow", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to update flow", nil, "")
	}

	// Update steps if provided
	if req.Steps != nil {
		if err := validateChatbotFlowSteps(*req.Steps); err != nil {
			tx.Rollback()
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, err.Error(), nil, "")
		}
		// Delete existing steps
		if err := tx.Where("flow_id = ?", id).Delete(&models.ChatbotFlowStep{}).Error; err != nil {
			tx.Rollback()
			a.Log.Error("Failed to update flow steps", "error", err)
			return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to update flow steps", nil, "")
		}

		// Create new steps
		for i, stepReq := range *req.Steps {
			// Convert buttons to JSONBArray
			var buttons models.JSONBArray
			for _, btn := range stepReq.Buttons {
				buttons = append(buttons, btn)
			}

			step := models.ChatbotFlowStep{
				BaseModel:       models.BaseModel{ID: uuid.New()},
				FlowID:          id,
				StepName:        stepReq.StepName,
				StepOrder:       i + 1,
				Message:         stepReq.Message,
				MessageType:     stepReq.MessageType,
				InputType:       stepReq.InputType,
				InputConfig:     models.JSONB(stepReq.InputConfig),
				ApiConfig:       models.JSONB(stepReq.ApiConfig),
				Buttons:         buttons,
				TransferConfig:  models.JSONB(stepReq.TransferConfig),
				ValidationRegex: stepReq.ValidationRegex,
				ValidationError: stepReq.ValidationError,
				StoreAs:         stepReq.StoreAs,
				NextStep:        stepReq.NextStep,
				ConditionalNext: models.JSONB(stepReq.ConditionalNext),
				SkipCondition:   stepReq.SkipCondition,
				RetryOnInvalid:  stepReq.RetryOnInvalid,
				MaxRetries:      stepReq.MaxRetries,
			}
			if step.MessageType == "" {
				step.MessageType = models.FlowStepTypeText
			}
			if step.MaxRetries == 0 {
				step.MaxRetries = 3
			}
			if err := tx.Create(&step).Error; err != nil {
				tx.Rollback()
				a.Log.Error("Failed to create flow step", "error", err)
				return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create flow step", nil, "")
			}
		}
	}

	if err := tx.Commit().Error; err != nil {
		a.Log.Error("Failed to commit flow update", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to update flow", nil, "")
	}

	// Invalidate cache
	a.InvalidateChatbotFlowsCache(orgID)

	// Build extra changes for steps if they were updated
	var reqSteps []FlowStepRequest
	if req.Steps != nil {
		reqSteps = *req.Steps
	}
	var extraChanges []map[string]any
	if len(reqSteps) > 0 {
		// Build old step lookup by name
		oldStepMap := make(map[string]models.ChatbotFlowStep)
		for _, s := range oldFlow.Steps {
			oldStepMap[s.StepName] = s
		}

		// Detect added, removed, and modified steps
		var added, modified []string
		newStepNames := make(map[string]bool)
		for _, s := range reqSteps {
			newStepNames[s.StepName] = true
			old, exists := oldStepMap[s.StepName]
			if !exists {
				added = append(added, s.StepName)
			} else {
				// Check individual fields and log each change
				if old.Message != s.Message {
					extraChanges = append(extraChanges, map[string]any{
						"field": s.StepName + " → message", "old_value": old.Message, "new_value": s.Message,
					})
					modified = append(modified, s.StepName)
				}
				if string(old.MessageType) != string(s.MessageType) {
					extraChanges = append(extraChanges, map[string]any{
						"field": s.StepName + " → type", "old_value": string(old.MessageType), "new_value": string(s.MessageType),
					})
					if len(modified) == 0 || modified[len(modified)-1] != s.StepName {
						modified = append(modified, s.StepName)
					}
				}
				if old.NextStep != s.NextStep {
					extraChanges = append(extraChanges, map[string]any{
						"field": s.StepName + " → next_step", "old_value": old.NextStep, "new_value": s.NextStep,
					})
					if len(modified) == 0 || modified[len(modified)-1] != s.StepName {
						modified = append(modified, s.StepName)
					}
				}
				if string(old.InputType) != string(s.InputType) {
					extraChanges = append(extraChanges, map[string]any{
						"field": s.StepName + " → input_type", "old_value": string(old.InputType), "new_value": s.InputType,
					})
					if len(modified) == 0 || modified[len(modified)-1] != s.StepName {
						modified = append(modified, s.StepName)
					}
				}
				if old.StoreAs != s.StoreAs {
					extraChanges = append(extraChanges, map[string]any{
						"field": s.StepName + " → store_as", "old_value": old.StoreAs, "new_value": s.StoreAs,
					})
					if len(modified) == 0 || modified[len(modified)-1] != s.StepName {
						modified = append(modified, s.StepName)
					}
				}
			}
		}
		var removed []string
		for _, s := range oldFlow.Steps {
			if !newStepNames[s.StepName] {
				removed = append(removed, s.StepName)
			}
		}

		if len(added) > 0 {
			extraChanges = append(extraChanges, map[string]any{
				"field": "steps_added", "old_value": nil, "new_value": strings.Join(added, ", "),
			})
		}
		if len(removed) > 0 {
			extraChanges = append(extraChanges, map[string]any{
				"field": "steps_removed", "old_value": strings.Join(removed, ", "), "new_value": nil,
			})
		}
		if len(oldFlow.Steps) != len(reqSteps) {
			extraChanges = append(extraChanges, map[string]any{
				"field": "step_count", "old_value": fmt.Sprintf("%d", len(oldFlow.Steps)), "new_value": fmt.Sprintf("%d", len(reqSteps)),
			})
		}
	}

	a.logAudit(orgID, userID,
		"chatbot_flow", flow.ID, models.AuditActionUpdated, &oldFlow, flow, extraChanges...)

	return r.SendEnvelope(map[string]any{
		"message": "Flow updated successfully",
	})
}

// DeleteChatbotFlow deletes a chatbot flow
func (a *App) DeleteChatbotFlow(r *fastglue.Request) error {
	orgID, userID, err := a.getOrgAndUserID(r)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusUnauthorized, "Unauthorized", nil, "")
	}

	if !a.HasPermission(userID, models.ResourceFlowsChatbot, models.ActionDelete, orgID) {
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, "Permission denied", nil, "")
	}

	id, err := parsePathUUID(r, "id", "flow")
	if err != nil {
		return nil
	}

	// Load flow for audit before deleting
	var flowForAudit models.ChatbotFlow
	a.DB.Where("id = ? AND organization_id = ?", id, orgID).First(&flowForAudit)

	tx := a.DB.Begin()

	// Delete flow
	result := tx.Where("id = ? AND organization_id = ?", id, orgID).Delete(&models.ChatbotFlow{})
	if result.Error != nil {
		tx.Rollback()
		a.Log.Error("Failed to delete flow", "error", result.Error)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to delete flow", nil, "")
	}
	if result.RowsAffected == 0 {
		tx.Rollback()
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, "Flow not found", nil, "")
	}

	// The step engine still owns chatbot_flow_steps, so remove the flow's steps
	// too. Guarded by HasTable (upstream #585) so installs without the legacy
	// table can still delete flows.
	if tx.Migrator().HasTable(&models.ChatbotFlowStep{}) {
		if err := tx.Where("flow_id = ?", id).Delete(&models.ChatbotFlowStep{}).Error; err != nil {
			tx.Rollback()
			a.Log.Error("Failed to delete flow steps", "error", err)
			return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to delete flow steps", nil, "")
		}
	}

	if err := tx.Commit().Error; err != nil {
		a.Log.Error("Failed to commit flow delete", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to delete flow", nil, "")
	}

	// Invalidate cache
	a.InvalidateChatbotFlowsCache(orgID)

	a.logAudit(orgID, userID,
		"chatbot_flow", id, models.AuditActionDeleted, &flowForAudit, nil)

	return r.SendEnvelope(map[string]any{
		"message": "Flow deleted successfully",
	})
}

// DuplicateChatbotFlow creates a copy of an existing chatbot flow.
//
// The copy is created DISABLED so it cannot compete with the source flow for
// the same trigger keywords until the user has reviewed it. This mirrors
// DuplicateFlow, which creates WhatsApp flow copies in DRAFT status.
func (a *App) DuplicateChatbotFlow(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceFlowsChatbot, models.ActionWrite)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "flow")
	if err != nil {
		return nil
	}

	src, err := findByIDAndOrg[models.ChatbotFlow](
		a.DB.Preload("Steps", func(db *gorm.DB) *gorm.DB { return db.Order("step_order ASC") }),
		r, id, orgID, "Flow")
	if err != nil {
		return nil
	}

	newFlow := models.ChatbotFlow{
		BaseModel:      models.BaseModel{ID: uuid.New()},
		OrganizationID: orgID,
		Name:           src.Name + " (Copy)",
		// Disabled on purpose: an enabled copy would share the source's
		// trigger keywords and make keyword routing ambiguous.
		IsEnabled:          false,
		WhatsAppAccount:    src.WhatsAppAccount,
		Description:        src.Description,
		TriggerKeywords:    src.TriggerKeywords,
		TriggerButtonID:    src.TriggerButtonID,
		InitialMessage:     src.InitialMessage,
		InitialMessageType: src.InitialMessageType,
		InitialTemplateID:  src.InitialTemplateID,
		CompletionMessage:  src.CompletionMessage,
		OnCompleteAction:   src.OnCompleteAction,
		CompletionConfig:   src.CompletionConfig,
		TimeoutMessage:     src.TimeoutMessage,
		CancelKeywords:     src.CancelKeywords,
		PanelConfig:        src.PanelConfig,
		CanvasLayout:       src.CanvasLayout,
		Graph:              src.Graph,
		CreatedByID:        &userID,
		UpdatedByID:        &userID,

		InitialMediaType:       src.InitialMediaType,
		InitialMediaURL:        src.InitialMediaURL,
		InitialButtons:         src.InitialButtons,
		InitialConditionalNext: src.InitialConditionalNext,
		InitialStoreAs:         src.InitialStoreAs,
	}

	tx := a.DB.Begin()
	if err := tx.Create(&newFlow).Error; err != nil {
		tx.Rollback()
		a.Log.Error("Failed to duplicate chatbot flow", "error", err, "source_flow_id", id)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to duplicate flow", nil, "")
	}

	// IsEnabled is tagged `gorm:"default:true"`, and GORM omits zero-value
	// fields that carry a default - so the false set above is written as the
	// column default (true). Force it within the same transaction so the copy
	// is never briefly visible as an enabled flow.
	if err := tx.Model(&newFlow).Update("is_enabled", false).Error; err != nil {
		tx.Rollback()
		a.Log.Error("Failed to disable duplicated flow", "error", err, "new_flow_id", newFlow.ID)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to duplicate flow", nil, "")
	}

	// The step engine runs every flow, so the copy needs its own steps.
	for _, srcStep := range src.Steps {
		step := srcStep
		step.BaseModel = models.BaseModel{ID: uuid.New()}
		step.FlowID = newFlow.ID
		if err := tx.Create(&step).Error; err != nil {
			tx.Rollback()
			a.Log.Error("Failed to duplicate flow step", "error", err, "source_flow_id", id)
			return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to duplicate flow", nil, "")
		}
	}

	if err := tx.Commit().Error; err != nil {
		a.Log.Error("Failed to commit flow duplicate", "error", err, "source_flow_id", id)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to duplicate flow", nil, "")
	}
	newFlow.IsEnabled = false

	// Invalidate cache
	a.InvalidateChatbotFlowsCache(orgID)

	a.logAudit(orgID, userID,
		"chatbot_flow", newFlow.ID, models.AuditActionCreated, nil, &newFlow)

	a.Log.Info("Chatbot flow duplicated", "source_flow_id", id, "new_flow_id", newFlow.ID)

	return r.SendEnvelope(map[string]any{
		"id":      newFlow.ID.String(),
		"message": "Flow duplicated successfully",
	})
}

// ListAIContexts lists all AI contexts
func (a *App) ListAIContexts(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceChatbotAI, models.ActionRead)
	if err != nil {
		return nil
	}

	pg := parsePagination(r)
	search := string(r.RequestCtx.QueryArgs().Peek("search"))

	query := a.DB.Model(&models.AIContext{}).Where("organization_id = ?", orgID)

	// Apply search filter - search by name, static content, or trigger keywords
	if search != "" {
		searchPattern := "%" + search + "%"
		query = query.Where("name ILIKE ? OR static_content ILIKE ? OR trigger_keywords::text ILIKE ?", searchPattern, searchPattern, searchPattern)
	}

	var total int64
	query.Count(&total)

	var contexts []models.AIContext
	if err := pg.Apply(query.Preload("CreatedBy").Preload("UpdatedBy").Order("priority DESC, created_at DESC")).
		Find(&contexts).Error; err != nil {
		a.Log.Error("Failed to fetch AI contexts", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to fetch AI contexts", nil, "")
	}

	response := make([]AIContextResponse, len(contexts))
	for i, ctx := range contexts {
		resp := AIContextResponse{
			ID:              ctx.ID.String(),
			Name:            ctx.Name,
			ContextType:     ctx.ContextType,
			TriggerKeywords: ctx.TriggerKeywords,
			StaticContent:   ctx.StaticContent,
			ApiConfig:       ctx.ApiConfig,
			Enabled:         ctx.IsEnabled,
			Priority:        ctx.Priority,
			CreatedAt:       ctx.CreatedAt.Format(time.RFC3339),
			UpdatedAt:       ctx.UpdatedAt.Format(time.RFC3339),
		}
		if ctx.CreatedBy != nil {
			resp.CreatedByName = ctx.CreatedBy.FullName
		}
		if ctx.UpdatedBy != nil {
			resp.UpdatedByName = ctx.UpdatedBy.FullName
		}
		response[i] = resp
	}

	return r.SendEnvelope(listEnvelope("contexts", response, total, pg))
}

// CreateAIContext creates a new AI context
func (a *App) CreateAIContext(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceChatbotAI, models.ActionWrite)
	if err != nil {
		return nil
	}

	var req struct {
		Name            string             `json:"name"`
		ContextType     models.ContextType `json:"context_type"`
		TriggerKeywords []string           `json:"trigger_keywords"`
		StaticContent   string             `json:"static_content"`
		ApiConfig       models.JSONB       `json:"api_config"`
		Priority        int                `json:"priority"`
		Enabled         *bool              `json:"enabled"`
	}

	if err := json.Unmarshal(r.RequestCtx.PostBody(), &req); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid request body", nil, "")
	}

	if req.Name == "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Name is required", nil, "")
	}
	if req.ContextType == "" {
		req.ContextType = models.ContextTypeStatic
	}

	// Omitted "enabled" keeps the model default of true; false is honoured.
	isEnabled := boolOrTrue(req.Enabled)

	ctx := models.AIContext{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  orgID,
		Name:            req.Name,
		ContextType:     req.ContextType,
		TriggerKeywords: req.TriggerKeywords,
		StaticContent:   req.StaticContent,
		ApiConfig:       req.ApiConfig,
		Priority:        req.Priority,
		IsEnabled:       isEnabled,
		CreatedByID:     &userID,
		UpdatedByID:     &userID,
	}

	if err := createWithFlag(a.DB, &ctx, "is_enabled", isEnabled); err != nil {
		a.Log.Error("Failed to create AI context", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to create AI context", nil, "")
	}
	ctx.IsEnabled = isEnabled

	// Invalidate cache
	a.InvalidateAIContextsCache(orgID)

	a.logAudit(orgID, userID, "ai_context", ctx.ID, models.AuditActionCreated, nil, &ctx)

	return r.SendEnvelope(map[string]any{
		"id":      ctx.ID.String(),
		"message": "AI context created successfully",
	})
}

// GetAIContext gets a single AI context
func (a *App) GetAIContext(r *fastglue.Request) error {
	orgID, _, err := a.requireAuth(r, models.ResourceChatbotAI, models.ActionRead)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "context")
	if err != nil {
		return nil
	}

	var aiCtx models.AIContext
	if err := a.DB.Where("id = ? AND organization_id = ?", id, orgID).
		Preload("CreatedBy").Preload("UpdatedBy").
		First(&aiCtx).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, "AI context not found", nil, "")
	}

	response := AIContextResponse{
		ID:              aiCtx.ID.String(),
		Name:            aiCtx.Name,
		ContextType:     aiCtx.ContextType,
		TriggerKeywords: aiCtx.TriggerKeywords,
		StaticContent:   aiCtx.StaticContent,
		ApiConfig:       aiCtx.ApiConfig,
		Enabled:         aiCtx.IsEnabled,
		Priority:        aiCtx.Priority,
		CreatedAt:       aiCtx.CreatedAt.Format(time.RFC3339),
		UpdatedAt:       aiCtx.UpdatedAt.Format(time.RFC3339),
	}
	if aiCtx.CreatedBy != nil {
		response.CreatedByName = aiCtx.CreatedBy.FullName
	}
	if aiCtx.UpdatedBy != nil {
		response.UpdatedByName = aiCtx.UpdatedBy.FullName
	}

	return r.SendEnvelope(response)
}

// UpdateAIContext updates an AI context
func (a *App) UpdateAIContext(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceChatbotAI, models.ActionWrite)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "context")
	if err != nil {
		return nil
	}

	aiCtx, err := findByIDAndOrg[models.AIContext](a.DB, r, id, orgID, "AI context")
	if err != nil {
		return nil
	}

	// Capture old state for audit
	oldCtx := *aiCtx

	var req struct {
		Name            *string             `json:"name"`
		ContextType     *models.ContextType `json:"context_type"`
		TriggerKeywords []string            `json:"trigger_keywords"`
		StaticContent   *string             `json:"static_content"`
		ApiConfig       *models.JSONB       `json:"api_config"`
		Priority        *int                `json:"priority"`
		Enabled         *bool               `json:"enabled"`
	}

	if err := json.Unmarshal(r.RequestCtx.PostBody(), &req); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid request body", nil, "")
	}

	if req.Name != nil {
		aiCtx.Name = *req.Name
	}
	if req.ContextType != nil {
		aiCtx.ContextType = *req.ContextType
	}
	if len(req.TriggerKeywords) > 0 {
		aiCtx.TriggerKeywords = req.TriggerKeywords
	}
	if req.StaticContent != nil {
		aiCtx.StaticContent = *req.StaticContent
	}
	if req.ApiConfig != nil {
		aiCtx.ApiConfig = *req.ApiConfig
	}
	if req.Priority != nil {
		aiCtx.Priority = *req.Priority
	}
	if req.Enabled != nil {
		aiCtx.IsEnabled = *req.Enabled
	}
	aiCtx.UpdatedByID = &userID

	if err := a.DB.Save(aiCtx).Error; err != nil {
		a.Log.Error("Failed to update AI context", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to update AI context", nil, "")
	}

	// Invalidate cache
	a.InvalidateAIContextsCache(orgID)

	a.logAudit(orgID, userID, "ai_context", aiCtx.ID, models.AuditActionUpdated, &oldCtx, aiCtx)

	return r.SendEnvelope(map[string]any{
		"message": "AI context updated successfully",
	})
}

// DeleteAIContext deletes an AI context
func (a *App) DeleteAIContext(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceChatbotAI, models.ActionDelete)
	if err != nil {
		return nil
	}

	id, err := parsePathUUID(r, "id", "context")
	if err != nil {
		return nil
	}

	// Load the context before deleting for audit
	var aiCtx models.AIContext
	if err := a.DB.Where("id = ? AND organization_id = ?", id, orgID).First(&aiCtx).Error; err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, "AI context not found", nil, "")
	}

	if err := a.DB.Delete(&aiCtx).Error; err != nil {
		a.Log.Error("Failed to delete AI context", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to delete AI context", nil, "")
	}

	// Invalidate cache
	a.InvalidateAIContextsCache(orgID)

	a.logAudit(orgID, userID, "ai_context", id, models.AuditActionDeleted, &aiCtx, nil)

	return r.SendEnvelope(map[string]any{
		"message": "AI context deleted successfully",
	})
}

// getChatbotStats returns chatbot statistics for an organization
func (a *App) getChatbotStats(orgID uuid.UUID) ChatbotStatsResponse {
	var stats ChatbotStatsResponse

	// Total sessions
	a.DB.Model(&models.ChatbotSession{}).
		Where("organization_id = ?", orgID).
		Count(&stats.TotalSessions)

	// Active sessions
	a.DB.Model(&models.ChatbotSession{}).
		Where("organization_id = ? AND status = ?", orgID, models.SessionStatusActive).
		Count(&stats.ActiveSessions)

	// Messages handled (from chatbot_session_messages)
	a.DB.Model(&models.ChatbotSessionMessage{}).
		Joins("JOIN chatbot_sessions ON chatbot_sessions.id = chatbot_session_messages.session_id").
		Where("chatbot_sessions.organization_id = ?", orgID).
		Count(&stats.MessagesHandled)

	// Agent transfers
	a.DB.Model(&models.AgentTransfer{}).
		Where("organization_id = ?", orgID).
		Count(&stats.AgentTransfers)

	// Keywords count
	a.DB.Model(&models.KeywordRule{}).
		Where("organization_id = ?", orgID).
		Count(&stats.KeywordsCount)

	// Flows count
	a.DB.Model(&models.ChatbotFlow{}).
		Where("organization_id = ?", orgID).
		Count(&stats.FlowsCount)

	// AI contexts count
	a.DB.Model(&models.AIContext{}).
		Where("organization_id = ?", orgID).
		Count(&stats.AIContextsCount)

	return stats
}
