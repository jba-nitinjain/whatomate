package handlers_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nikyjain/whatomate/internal/contactutil"
	"github.com/nikyjain/whatomate/internal/handlers"
	"github.com/nikyjain/whatomate/internal/models"
	"github.com/nikyjain/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

type crmFixture struct {
	app   *handlers.App
	org   *models.Organization
	admin *models.User
}

func newCRMFixture(t *testing.T) *crmFixture {
	t.Helper()
	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	admin := testutil.CreateTestUser(t, app.DB, org.ID, withPerms(t, app, org.ID, "crm:read", "crm:write", "crm:delete"))
	return &crmFixture{app: app, org: org, admin: admin}
}

func (f *crmFixture) call(t *testing.T, h func(*fastglue.Request) error, userID uuid.UUID, body any, params map[string]string) *fastglue.Request {
	t.Helper()
	var req *fastglue.Request
	if body != nil {
		req = testutil.NewJSONRequest(t, body)
	} else {
		req = testutil.NewGETRequest(t)
	}
	testutil.SetAuthContext(req, f.org.ID, userID)
	for k, v := range params {
		testutil.SetPathParam(req, k, v)
	}
	require.NoError(t, h(req))
	return req
}

func decodeData[T any](t *testing.T, req *fastglue.Request) T {
	t.Helper()
	var env struct {
		Data T `json:"data"`
	}
	require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &env), string(testutil.GetResponseBody(req)))
	return env.Data
}

func (f *crmFixture) pipeline(t *testing.T) models.CRMPipeline {
	t.Helper()
	req := f.call(t, f.app.CreateCRMPipeline, f.admin.ID, map[string]any{"name": "Sales"}, nil)
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req), string(testutil.GetResponseBody(req)))
	return decodeData[models.CRMPipeline](t, req)
}

func crmCampaign(t *testing.T, app *handlers.App, orgID, userID uuid.UUID) *models.BulkMessageCampaign {
	t.Helper()
	account := testutil.CreateTestWhatsAppAccount(t, app.DB, orgID)
	tmpl := testutil.CreateTestTemplate(t, app.DB, orgID, account.Name)
	return createTestCampaign(t, app, orgID, tmpl.ID, userID, account.Name, models.CampaignStatusCompleted)
}

func stageByName(p models.CRMPipeline, name string) models.CRMPipelineStage {
	for _, s := range p.Stages {
		if s.Name == name {
			return s
		}
	}
	return models.CRMPipelineStage{}
}

func TestCRM_CreatePipelineSeedsStagesAndDefault(t *testing.T) {
	t.Parallel()
	f := newCRMFixture(t)
	p := f.pipeline(t)
	assert.True(t, p.IsDefault)
	assert.Equal(t, "INR", p.Currency)
	require.Len(t, p.Stages, 5)
	assert.Equal(t, "New", p.Stages[0].Name)
	assert.True(t, stageByName(p, "Won").IsWon)
	assert.True(t, stageByName(p, "Lost").IsLost)
}

func TestCRM_DealLifecycle(t *testing.T) {
	t.Parallel()
	f := newCRMFixture(t)
	p := f.pipeline(t)
	contact := testutil.CreateTestContact(t, f.app.DB, f.org.ID)

	req := f.call(t, f.app.CreateCRMDeal, f.admin.ID, map[string]any{"pipeline_id": p.ID, "contact_id": contact.ID, "value": 1500.5}, nil)
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req), string(testutil.GetResponseBody(req)))
	deal := decodeData[handlers.CRMDealResponse](t, req)
	assert.Equal(t, p.Stages[0].ID, deal.StageID)
	assert.Equal(t, models.CRMDealOpen, deal.Status)
	assert.Equal(t, contact.PhoneNumber, deal.ContactPhone)

	// A second open deal for the same contact and pipeline is refused.
	req = f.call(t, f.app.CreateCRMDeal, f.admin.ID, map[string]any{"pipeline_id": p.ID, "contact_id": contact.ID}, nil)
	assert.Equal(t, fasthttp.StatusConflict, testutil.GetResponseStatusCode(req))

	// Moving into the Won stage closes the deal.
	won := stageByName(p, "Won")
	req = f.call(t, f.app.MoveCRMDeal, f.admin.ID, map[string]any{"stage_id": won.ID}, map[string]string{"id": deal.ID.String()})
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req), string(testutil.GetResponseBody(req)))
	assert.Equal(t, models.CRMDealWon, decodeData[handlers.CRMDealResponse](t, req).Status)

	// Board lists the won deal in the Won column and counts it in the win rate.
	req = f.call(t, f.app.GetCRMBoard, f.admin.ID, nil, map[string]string{"id": p.ID.String()})
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))
	board := decodeData[struct {
		DealsByStage map[string][]handlers.CRMDealResponse `json:"deals_by_stage"`
		Analytics    struct {
			WonRate float64 `json:"won_rate"`
		} `json:"analytics"`
	}](t, req)
	assert.Len(t, board.DealsByStage[won.ID.String()], 1)
	assert.Equal(t, 100.0, board.Analytics.WonRate)

	// Reopening via status moves it back to the first open stage.
	req = f.call(t, f.app.UpdateCRMDeal, f.admin.ID, map[string]any{"status": "open"}, map[string]string{"id": deal.ID.String()})
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req), string(testutil.GetResponseBody(req)))
	reopened := decodeData[handlers.CRMDealResponse](t, req)
	assert.Equal(t, p.Stages[0].ID, reopened.StageID)

	// A stage that still holds deals cannot be dropped.
	keep := []map[string]any{}
	for _, s := range p.Stages[1:] {
		keep = append(keep, map[string]any{"id": s.ID, "name": s.Name, "color": s.Color, "is_won": s.IsWon, "is_lost": s.IsLost})
	}
	req = f.call(t, f.app.ReplaceCRMStages, f.admin.ID, map[string]any{"stages": keep}, map[string]string{"id": p.ID.String()})
	assert.Equal(t, fasthttp.StatusConflict, testutil.GetResponseStatusCode(req))

	req = f.call(t, f.app.DeleteCRMDeal, f.admin.ID, nil, map[string]string{"id": deal.ID.String()})
	assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))
}

func TestCRM_CrossOrgReferencesAreRejected(t *testing.T) {
	t.Parallel()
	f := newCRMFixture(t)
	p := f.pipeline(t)
	otherOrg := testutil.CreateTestOrganization(t, f.app.DB)
	foreignContact := testutil.CreateTestContact(t, f.app.DB, otherOrg.ID)

	req := f.call(t, f.app.CreateCRMDeal, f.admin.ID, map[string]any{"pipeline_id": p.ID, "contact_id": foreignContact.ID}, nil)
	assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))

	otherUser := testutil.CreateTestUser(t, f.app.DB, otherOrg.ID)
	foreignCampaign := crmCampaign(t, f.app, otherOrg.ID, otherUser.ID)
	req = f.call(t, f.app.UpsertCRMCampaignRule, f.admin.ID, map[string]any{
		"campaign_id": foreignCampaign.ID, "auto_create_deal": true, "pipeline_id": p.ID, "stage_id": p.Stages[0].ID,
	}, nil)
	assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))
}

func TestCRM_ChatAgentCanReadContactDealsButNotWrite(t *testing.T) {
	t.Parallel()
	f := newCRMFixture(t)
	p := f.pipeline(t)
	contact := testutil.CreateTestContact(t, f.app.DB, f.org.ID)
	f.call(t, f.app.CreateCRMDeal, f.admin.ID, map[string]any{"pipeline_id": p.ID, "contact_id": contact.ID}, nil)

	agent := testutil.CreateTestUser(t, f.app.DB, f.org.ID, withPerms(t, f.app, f.org.ID, "chat:read"))
	req := f.call(t, f.app.ListContactCRMDeals, agent.ID, nil, map[string]string{"id": contact.ID.String()})
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))
	assert.Len(t, decodeData[struct {
		Deals []handlers.CRMDealResponse `json:"deals"`
	}](t, req).Deals, 1)

	req = f.call(t, f.app.CreateCRMPipeline, agent.ID, map[string]any{"name": "Nope"}, nil)
	assert.Equal(t, fasthttp.StatusForbidden, testutil.GetResponseStatusCode(req))
}

func TestCRM_ReplyTracking(t *testing.T) {
	t.Parallel()
	f := newCRMFixture(t)
	p := f.pipeline(t)
	contact := testutil.CreateTestContact(t, f.app.DB, f.org.ID)
	countDeals := func() int64 {
		var n int64
		f.app.DB.Model(&models.CRMDeal{}).Where("contact_id = ?", contact.ID).Count(&n)
		return n
	}

	// No rule and organic tracking off: an inbound message opens nothing.
	require.NoError(t, f.app.ProcessCRMEventForTest(true, f.org.ID, contact.ID))
	assert.Zero(t, countDeals())

	// Campaign sent to this number with a rule: the reply opens a campaign deal.
	campaign := crmCampaign(t, f.app, f.org.ID, f.admin.ID)
	sentAt := time.Now().Add(-2 * time.Hour)
	require.NoError(t, f.app.DB.Create(&models.BulkMessageRecipient{
		CampaignID: campaign.ID, PhoneNumber: contactutil.CanonicalPhone(contact.PhoneNumber), Status: models.MessageStatusDelivered, SentAt: &sentAt,
	}).Error)
	qualified := stageByName(p, "Qualified")
	req := f.call(t, f.app.UpsertCRMCampaignRule, f.admin.ID, map[string]any{
		"campaign_id": campaign.ID, "auto_create_deal": true, "pipeline_id": p.ID, "stage_id": qualified.ID,
	}, nil)
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req), string(testutil.GetResponseBody(req)))

	require.NoError(t, f.app.ProcessCRMEventForTest(true, f.org.ID, contact.ID))
	var deal models.CRMDeal
	require.NoError(t, f.app.DB.Where("contact_id = ?", contact.ID).First(&deal).Error)
	assert.Equal(t, models.CRMSourceCampaign, deal.Source)
	assert.Equal(t, qualified.ID, deal.StageID)
	assert.Equal(t, models.CRMReplyPendingStaff, deal.ReplyState)

	// Staff reply flips the deal to waiting on the customer; the next inbound flips it back.
	require.NoError(t, f.app.ProcessCRMEventForTest(false, f.org.ID, contact.ID))
	f.app.DB.First(&deal, "id = ?", deal.ID)
	assert.Equal(t, models.CRMReplyPendingCustomer, deal.ReplyState)
	require.NoError(t, f.app.ProcessCRMEventForTest(true, f.org.ID, contact.ID))
	f.app.DB.First(&deal, "id = ?", deal.ID)
	assert.Equal(t, models.CRMReplyPendingStaff, deal.ReplyState)

	// Once that deal is closed, the same campaign does not open another one.
	f.app.DB.Model(&deal).Update("status", models.CRMDealLost)
	require.NoError(t, f.app.ProcessCRMEventForTest(true, f.org.ID, contact.ID))
	assert.Equal(t, int64(1), countDeals())
}

func TestCRM_OrganicTracking(t *testing.T) {
	t.Parallel()
	f := newCRMFixture(t)
	p := f.pipeline(t)
	contact := testutil.CreateTestContact(t, f.app.DB, f.org.ID)

	req := f.call(t, f.app.UpdateCRMSettings, f.admin.ID, map[string]any{"organic_tracking_enabled": true}, nil)
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req), string(testutil.GetResponseBody(req)))

	require.NoError(t, f.app.ProcessCRMEventForTest(true, f.org.ID, contact.ID))
	var deal models.CRMDeal
	require.NoError(t, f.app.DB.Where("contact_id = ?", contact.ID).First(&deal).Error)
	assert.Equal(t, models.CRMSourceOrganic, deal.Source)
	assert.Equal(t, p.Stages[0].ID, deal.StageID)
}
