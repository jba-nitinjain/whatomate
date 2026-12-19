package handlers_test

import (
	"net/http"
	"testing"

	"github.com/nikyjain/whatomate/internal/models"
	"github.com/nikyjain/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
)

// A successful connection test saves Meta's display number on the account,
// so the Accounts list can show it without asking Meta again.
func TestApp_TestAccountConnection_SavesPhoneNumber(t *testing.T) {
	meta := newFakeMetaServer(t)
	app := newAppWithMeta(t, meta)
	org := testutil.CreateTestOrganization(t, app.DB)
	acc := createTestAccountForValidation(t, app.DB, org.ID, "phone-1", "biz-1")
	meta.listFn = func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"phone-1"}]}`))
	}

	req := testutil.NewGETRequest(t)
	testutil.SetAuthContext(req, org.ID, userWithKeys(t, app, org.ID, "accounts:read", "accounts:write").ID)
	testutil.SetPathParam(req, "id", acc.ID.String())
	require.NoError(t, app.TestAccountConnection(req))
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

	var saved models.WhatsAppAccount
	require.NoError(t, app.DB.First(&saved, "id = ?", acc.ID).Error)
	assert.Equal(t, "+1234567890", saved.PhoneNumber)
	assert.Equal(t, acc.UpdatedAt.Unix(), saved.UpdatedAt.Unix(), "saving the number is not a user edit")
}
