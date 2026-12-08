package handlers

import "github.com/google/uuid"

// ProcessCRMEventForTest runs one CRM reply-tracking event synchronously.
func (a *App) ProcessCRMEventForTest(inbound bool, orgID, contactID uuid.UUID) error {
	return a.processCRMEvent(a.DB, crmEvent{inbound: inbound, orgID: orgID, contactID: contactID})
}
