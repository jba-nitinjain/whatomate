package handlers

import (
	"strings"

	"github.com/nikyjain/whatomate/internal/models"
)

// saveAccountPhoneNumber stores the number Meta reported for an account
// (display_phone_number) so the Accounts screen can show it without asking
// Meta again. It is best-effort: an empty value or a failed write never
// affects the request that learned the number.
func (a *App) saveAccountPhoneNumber(account *models.WhatsAppAccount, number string) {
	number = strings.TrimSpace(number)
	if account == nil || number == "" || account.PhoneNumber == number {
		return
	}
	if err := a.DB.Model(&models.WhatsAppAccount{}).Where("id = ?", account.ID).
		UpdateColumn("phone_number", number).Error; err != nil {
		a.Log.Warn("Failed to save account phone number", "error", err, "account", account.Name)
		return
	}
	account.PhoneNumber = number
}
