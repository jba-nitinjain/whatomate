package handlers_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/nikyjain/whatomate/internal/handlers"
	"github.com/nikyjain/whatomate/internal/models"
	"github.com/nikyjain/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
)

// With two numbers, each keeps its own copy of a template under the same name.
// account_name must pick that account's copy, not whichever row comes first.
func TestApp_SendTemplateMessage_TemplateNameScopedToAccount(t *testing.T) {
	t.Parallel()
	mockServer := newMockWhatsAppServer()
	defer mockServer.close()

	app := newMsgTestApp(t, mockServer)
	org := testutil.CreateTestOrganization(t, app.DB)
	adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
	user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
	accountA := createTestAccount(t, app, org.ID)
	// A second number in the same org needs its own phone ID.
	accountB := &models.WhatsAppAccount{
		BaseModel:          models.BaseModel{ID: uuid.New()},
		OrganizationID:     org.ID,
		Name:               "test-account-" + uuid.New().String()[:8],
		PhoneID:            "phone-456",
		BusinessID:         "business-123",
		AccessToken:        "test-token",
		WebhookVerifyToken: "webhook-token",
		APIVersion:         "v18.0",
		Status:             "active",
	}
	require.NoError(t, app.DB.Create(accountB).Error)

	// Account A's copy is created first, so a name-only lookup finds it.
	tplA := createTestTemplate(t, app, org.ID, accountA.Name)
	tplA.BodyContent = "From A: hello {{name}}"
	require.NoError(t, app.DB.Save(tplA).Error)

	tplB := createTestTemplate(t, app, org.ID, accountB.Name)
	tplB.Name = tplA.Name
	tplB.Language = "hi"
	tplB.BodyContent = "From B: hello {{name}}"
	require.NoError(t, app.DB.Save(tplB).Error)

	send := func(accountName string) handlers.MessageResponse {
		req := testutil.NewJSONRequest(t, map[string]any{
			"phone_number":    "919800000" + accountName[len(accountName)-3:],
			"template_name":   tplA.Name,
			"account_name":    accountName,
			"template_params": map[string]string{"name": "Asha"},
		})
		testutil.SetAuthContext(req, org.ID, user.ID)
		require.NoError(t, app.SendTemplateMessage(req))
		require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req), string(testutil.GetResponseBody(req)))
		var resp struct {
			Data handlers.MessageResponse `json:"data"`
		}
		require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &resp))
		return resp.Data
	}

	gotB := send(accountB.Name)
	assert.Equal(t, accountB.Name, gotB.WhatsAppAccount)
	assert.Equal(t, "From B: hello Asha", gotB.Content.(map[string]any)["body"])

	gotA := send(accountA.Name)
	assert.Equal(t, accountA.Name, gotA.WhatsAppAccount)
	assert.Equal(t, "From A: hello Asha", gotA.Content.(map[string]any)["body"])
}
