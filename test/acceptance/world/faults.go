//go:build acceptance

package world

import "personal-finance/test/acceptance/harness"

func (w *World) FailSaving(description string) error {
	return w.db.Exec(`INSERT INTO `+harness.FaultsTable+` (user_id, description) VALUES (?, ?)`, w.UserID, description).Error
}

func (w *World) ClearFaults() error {
	return w.db.Exec(`DELETE FROM `+harness.FaultsTable+` WHERE user_id = ?`, w.UserID).Error
}
