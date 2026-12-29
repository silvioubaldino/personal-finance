package domain

import (
	"encoding/json"
	"personal-finance/internal/domain/money"
	"time"

	"github.com/google/uuid"
)

type CreditCard struct {
	ID              *uuid.UUID  `json:"id,omitempty" gorm:"primaryKey"`
	Name            string      `json:"name"`
	CreditLimit     money.Cents `json:"credit_limit"`
	ClosingDay      int         `json:"closing_day"`
	DueDay          int         `json:"due_day"`
	Color           string      `json:"color,omitempty"`
	DefaultWalletID *uuid.UUID  `json:"default_wallet_id"`
	DefaultWallet   Wallet      `json:"wallets,omitempty"`
	UserID          string      `json:"user_id"`
	DateCreate      time.Time   `json:"date_create"`
	DateUpdate      time.Time   `json:"date_update"`
}

type CreditCardWithOpenInvoices struct {
	CreditCard
	OpenInvoices []Invoice `json:"open_invoices"`
}

func (c CreditCard) HasSufficientLimit(amount money.Cents) bool {
	if amount >= 0 {
		return true
	}
	return c.CreditLimit+amount >= 0
}

func (v CreditCard) MarshalJSON() ([]byte, error) {
	type alias CreditCard
	return json.Marshal(struct {
		alias
		CreditLimit      money.Reais `json:"credit_limit"`
		CreditLimitCents money.Cents `json:"credit_limit_cents"`
	}{
		alias:            alias(v),
		CreditLimit:      v.CreditLimit.Reais(),
		CreditLimitCents: v.CreditLimit,
	})
}

func (v *CreditCard) UnmarshalJSON(data []byte) error {
	type alias CreditCard
	aux := struct {
		*alias
		CreditLimit      *money.Reais `json:"credit_limit"`
		CreditLimitCents *money.Cents `json:"credit_limit_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	return money.Assign(&v.CreditLimit, "credit_limit", aux.CreditLimit, aux.CreditLimitCents)
}

func (v CreditCardWithOpenInvoices) MarshalJSON() ([]byte, error) {
	type alias CreditCard
	return json.Marshal(struct {
		alias
		CreditLimit      money.Reais `json:"credit_limit"`
		CreditLimitCents money.Cents `json:"credit_limit_cents"`
		OpenInvoices     []Invoice   `json:"open_invoices"`
	}{
		alias:            alias(v.CreditCard),
		CreditLimit:      v.CreditLimit.Reais(),
		CreditLimitCents: v.CreditLimit,
		OpenInvoices:     v.OpenInvoices,
	})
}

func (v *CreditCardWithOpenInvoices) UnmarshalJSON(data []byte) error {
	var aux struct {
		OpenInvoices []Invoice `json:"open_invoices"`
	}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	v.OpenInvoices = aux.OpenInvoices
	return v.CreditCard.UnmarshalJSON(data)
}
