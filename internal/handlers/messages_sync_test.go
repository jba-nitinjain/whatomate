package handlers_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nikyjain/whatomate/internal/models"
	"github.com/nikyjain/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
)

func TestApp_SyncMessages(t *testing.T) {
	t.Parallel()

	t.Run("missing updated_since returns 400", func(t *testing.T) {
		app := newTestApp(t)
		org := testutil.CreateTestOrganization(t, app.DB)
		user := testutil.CreateTestUser(t, app.DB, org.ID, withPerms(t, app, org.ID, "chat:read"))

		req := testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SyncMessages(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))
	})

	t.Run("respects assignment scoping and keyset cursor", func(t *testing.T) {
		app := newTestApp(t)
		org := testutil.CreateTestOrganization(t, app.DB)
		agent := testutil.CreateTestUser(t, app.DB, org.ID, withPerms(t, app, org.ID, "chat:read"))
		other := testutil.CreateTestUser(t, app.DB, org.ID, withPerms(t, app, org.ID, "chat:read"))

		assignedContact := testutil.CreateTestContact(t, app.DB, org.ID, testutil.WithAssignedUser(&agent.ID))
		unassignedContact := testutil.CreateTestContact(t, app.DB, org.ID, testutil.WithAssignedUser(&other.ID))

		since := time.Now().Add(-1 * time.Hour).UTC()
		msg1 := testutil.CreateTestMessage(t, app.DB, org.ID, assignedContact.ID, models.DirectionIncoming, "hello")
		_ = testutil.CreateTestMessage(t, app.DB, org.ID, unassignedContact.ID, models.DirectionIncoming, "hidden")

		req := testutil.NewGETRequest(t)
		testutil.SetAuthContext(req, org.ID, agent.ID)
		testutil.SetQueryParam(req, "updated_since", since.Format(time.RFC3339))
		testutil.SetQueryParam(req, "limit", 10)

		err := app.SyncMessages(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var env struct {
			Data struct {
				Messages []models.Message `json:"messages"`
				HasMore  bool             `json:"has_more"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &env))
		require.Len(t, env.Data.Messages, 1)
		assert.Equal(t, msg1.ID, env.Data.Messages[0].ID)
		assert.False(t, env.Data.HasMore)
	})
}

func TestApp_AssignContact_OptimisticLock(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	admin := testutil.CreateTestUser(t, app.DB, org.ID, withPerms(t, app, org.ID, "contacts:read", "contacts:write"))
	agent1 := testutil.CreateTestUser(t, app.DB, org.ID, withPerms(t, app, org.ID, "chat:read"))
	agent2 := testutil.CreateTestUser(t, app.DB, org.ID, withPerms(t, app, org.ID, "chat:read"))

	contact := testutil.CreateTestContact(t, app.DB, org.ID, testutil.WithAssignedUser(&agent1.ID))
	staleTime := contact.UpdatedAt.Add(-5 * time.Minute).UTC().Format(time.RFC3339)

	req := testutil.NewPUTRequest(t, map[string]any{
		"user_id":             agent2.ID,
		"expected_updated_at": staleTime,
	})
	testutil.SetAuthContext(req, org.ID, admin.ID)
	testutil.SetPathParam(req, "id", contact.ID.String())

	err := app.AssignContact(req)
	require.NoError(t, err)
	assert.Equal(t, fasthttp.StatusConflict, testutil.GetResponseStatusCode(req))

	// Without expected_updated_at, legacy web callers still succeed.
	reqLegacy := testutil.NewPUTRequest(t, map[string]any{
		"user_id": uuid.NullUUID{UUID: agent2.ID, Valid: true}.UUID,
	})
	testutil.SetAuthContext(reqLegacy, org.ID, admin.ID)
	testutil.SetPathParam(reqLegacy, "id", contact.ID.String())

	err = app.AssignContact(reqLegacy)
	require.NoError(t, err)
	assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(reqLegacy))
}
