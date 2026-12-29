package domain

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
)

type UserDataExport struct {
	ExportedAt    time.Time               `json:"exported_at"`
	UserID        string                  `json:"user_id"`
	Preferences   *User                   `json:"preferences,omitempty"`
	Consents      []UserConsent           `json:"consents,omitempty"`
	Wallets       []Wallet                `json:"wallets,omitempty"`
	Categories    []Category              `json:"categories,omitempty"`
	SubCategories []SubCategory           `json:"sub_categories,omitempty"`
	Movements     []Movement              `json:"movements,omitempty"`
	Recurrents    []RecurrentMovement     `json:"recurrent_movements,omitempty"`
	CreditCards   []CreditCard            `json:"credit_cards,omitempty"`
	Invoices      []Invoice               `json:"invoices,omitempty"`
	Estimates     UserDataExportEstimates `json:"estimates,omitempty"`
}

type UserDataExportEstimates struct {
	Categories    []EstimateCategories    `json:"categories,omitempty"`
	SubCategories []EstimateSubCategories `json:"sub_categories,omitempty"`
}

func (e UserDataExport) MarshalJSON() ([]byte, error) {
	type alias UserDataExport
	encoded, err := json.Marshal(alias(e))
	if err != nil {
		return nil, err
	}

	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var document any
	if err := decoder.Decode(&document); err != nil {
		return nil, err
	}
	removeCents(document)

	return json.Marshal(document)
}

func removeCents(node any) {
	switch value := node.(type) {
	case map[string]any:
		for key, child := range value {
			if strings.HasSuffix(key, "_cents") {
				delete(value, key)
				continue
			}
			removeCents(child)
		}
	case []any:
		for _, child := range value {
			removeCents(child)
		}
	}
}
