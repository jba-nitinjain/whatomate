package handlers

import (
	"errors"

	"github.com/google/uuid"
	"github.com/nikyjain/whatomate/internal/models"
	"gorm.io/gorm"
)

// findTemplateByName looks a template up by name within an organisation.
//
// Each WhatsApp account keeps its own copy of a synced template, so with two
// numbers the same name can exist twice. When the caller already knows the
// sending account (account_name or phone_number_id), that account's copy is
// preferred; otherwise, or when that account has no copy, it falls back to
// the organisation-wide name match used before.
func (a *App) findTemplateByName(orgID uuid.UUID, name, accountName string) (*models.Template, error) {
	var tpl models.Template
	if accountName != "" {
		err := a.DB.Where("name = ? AND organization_id = ? AND whats_app_account = ?", name, orgID, accountName).
			First(&tpl).Error
		if err == nil {
			return &tpl, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	if err := a.DB.Where("name = ? AND organization_id = ?", name, orgID).First(&tpl).Error; err != nil {
		return nil, err
	}
	return &tpl, nil
}

// requestedSendAccountName returns the name of the account a template send
// explicitly asked for (phone_number_id first, then account_name), or "" when
// it asked for none or the phone number ID is unknown. Errors are left for the
// normal account resolution to report.
func (a *App) requestedSendAccountName(orgID uuid.UUID, phoneNumberID, accountName string) string {
	if phoneNumberID != "" {
		var acct models.WhatsAppAccount
		if err := a.DB.Select("name").Where("organization_id = ? AND phone_id = ?", orgID, phoneNumberID).
			First(&acct).Error; err != nil {
			return ""
		}
		return acct.Name
	}
	return accountName
}
