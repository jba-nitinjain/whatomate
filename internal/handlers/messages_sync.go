package handlers

import (
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nikyjain/whatomate/internal/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

// SyncCursor represents the deterministic keyset pagination cursor for message delta sync.
type SyncCursor struct {
	UpdatedAt time.Time `json:"updated_at"`
	ID        uuid.UUID `json:"id"`
}

// SyncMessages returns messages updated after updated_since using (updated_at, id) keyset pagination.
func (a *App) SyncMessages(r *fastglue.Request) error {
	orgID, userID, err := a.requireAuth(r, models.ResourceChat, models.ActionRead)
	if err != nil {
		return nil
	}

	updatedSinceRaw := strings.TrimSpace(string(r.RequestCtx.QueryArgs().Peek("updated_since")))
	if updatedSinceRaw == "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "updated_since is required", nil, "")
	}
	updatedSince, err := parseRFC3339Time(updatedSinceRaw)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid updated_since timestamp (expected RFC3339)", nil, "")
	}

	lastID := uuid.Nil
	if lastIDRaw := strings.TrimSpace(string(r.RequestCtx.QueryArgs().Peek("last_message_id"))); lastIDRaw != "" {
		parsedID, err := uuid.Parse(lastIDRaw)
		if err != nil {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid last_message_id UUID", nil, "")
		}
		lastID = parsedID
	}

	limit := 100
	if limitRaw := strings.TrimSpace(string(r.RequestCtx.QueryArgs().Peek("limit"))); limitRaw != "" {
		if parsed, err := strconv.Atoi(limitRaw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	if limit > 100 {
		limit = 100
	}

	query := a.DB.Where("organization_id = ?", orgID).
		Where("(updated_at, id) > (?, ?)", updatedSince, lastID)

	if !a.HasPermission(userID, models.ResourceContacts, models.ActionRead, orgID) {
		contactSubquery := a.scopeAssignedContact(
			a.DB.Model(&models.Contact{}).Select("id").Where("organization_id = ?", orgID),
			userID,
			orgID,
		)
		query = query.Where("contact_id IN (?)", contactSubquery)
	}

	var messages []models.Message
	if err := query.Order("updated_at ASC, id ASC").Limit(limit + 1).Find(&messages).Error; err != nil {
		a.Log.Error("Failed to sync messages", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, "Failed to sync messages", nil, "")
	}

	hasMore := len(messages) > limit
	if hasMore {
		messages = messages[:limit]
	}

	var nextCursor *SyncCursor
	if len(messages) > 0 {
		last := messages[len(messages)-1]
		nextCursor = &SyncCursor{
			UpdatedAt: last.UpdatedAt,
			ID:        last.ID,
		}
	}

	return r.SendEnvelope(map[string]any{
		"messages":    messages,
		"has_more":    hasMore,
		"next_cursor": nextCursor,
	})
}

func parseRFC3339Time(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, raw)
}

func uuidPtrEqual(a, b *uuid.UUID) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

// checkOptimisticLock validates an optional expected_updated_at RFC3339 timestamp.
// Returns (true, nil) if a 400 or 409 response was already sent.
func checkOptimisticLock(r *fastglue.Request, expectedRaw string, actualUpdatedAt time.Time, stateChanged bool, assignedTo *uuid.UUID, status string) (bool, error) {
	expectedRaw = strings.TrimSpace(expectedRaw)
	if expectedRaw == "" {
		return false, nil
	}
	expectedTime, err := parseRFC3339Time(expectedRaw)
	if err != nil {
		return true, r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid expected_updated_at timestamp (expected RFC3339)", nil, "")
	}
	if stateChanged && actualUpdatedAt.After(expectedTime) {
		return true, r.SendErrorEnvelope(fasthttp.StatusConflict, "conflict", map[string]any{
			"error":       "conflict",
			"assigned_to": assignedTo,
			"status":      status,
			"updated_at":  actualUpdatedAt,
		}, "")
	}
	return false, nil
}
