package handlers_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/nikyjain/whatomate/internal/models"
	"github.com/nikyjain/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
)

// Our step engine runs every flow, so a duplicate must carry its own copy of
// the steps and our rich initial-message fields, and start disabled.
func TestApp_DuplicateChatbotFlow_CopiesStepsDisabled(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	user := testutil.CreateTestUser(t, app.DB, org.ID, withPerms(t, app, org.ID, "flows.chatbot:write"))

	src := models.ChatbotFlow{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		WhatsAppAccount: "acc-" + uuid.NewString()[:8],
		Name:            "Signup",
		IsEnabled:       true,
		TriggerKeywords: models.StringArray{"join"},
		InitialMessage:  "Hi",
		InitialStoreAs:  "choice",
	}
	require.NoError(t, app.DB.Create(&src).Error)
	for i, name := range []string{"ask_name", "ask_city"} {
		require.NoError(t, app.DB.Create(&models.ChatbotFlowStep{
			BaseModel: models.BaseModel{ID: uuid.New()},
			FlowID:    src.ID, StepName: name, StepOrder: i + 1,
			Message: "Q" + name, MessageType: models.FlowStepTypeText, StoreAs: name,
		}).Error)
	}

	req := testutil.NewJSONRequest(t, map[string]any{})
	testutil.SetAuthContext(req, org.ID, user.ID)
	testutil.SetPathParam(req, "id", src.ID.String())
	require.NoError(t, app.DuplicateChatbotFlow(req))
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

	var resp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &resp))

	var copied models.ChatbotFlow
	require.NoError(t, app.DB.Preload("Steps").First(&copied, "id = ?", resp.Data.ID).Error)
	assert.Equal(t, "Signup (Copy)", copied.Name)
	assert.False(t, copied.IsEnabled)
	assert.Equal(t, "choice", copied.InitialStoreAs)
	require.Len(t, copied.Steps, 2)
	for _, s := range copied.Steps {
		assert.Equal(t, copied.ID, s.FlowID)
	}

	var srcSteps int64
	app.DB.Model(&models.ChatbotFlowStep{}).Where("flow_id = ?", src.ID).Count(&srcSteps)
	assert.EqualValues(t, 2, srcSteps, "source steps untouched")
}
