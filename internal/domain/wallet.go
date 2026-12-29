package domain

import (
	"encoding/json"
	"personal-finance/internal/domain/money"
	"time"

	"github.com/google/uuid"
)

type Wallet struct {
	ID             *uuid.UUID  `json:"id,omitempty" gorm:"primaryKey"`
	Description    string      `json:"description,omitempty"`
	Balance        money.Cents `json:"balance"`
	UserID         string      `json:"user_id"`
	InitialBalance money.Cents `json:"initial_balance"`
	InitialDate    time.Time   `json:"initial_date"`
	DateCreate     time.Time   `json:"date_create"`
	DateUpdate     time.Time   `json:"date_update"`
}

func (w *Wallet) HasSufficientBalance(amount money.Cents) bool {
	if amount >= 0 {
		return true
	}
	return w.Balance+amount >= 0
}

func (w *Wallet) Pay(amount money.Cents) error {
	if !w.HasSufficientBalance(amount) {
		return ErrWalletInsufficient
	}
	w.Balance += amount
	return nil
}

func (w *Wallet) RevertPayment(amount money.Cents) error {
	w.Balance -= amount
	return nil
}

func (v Wallet) MarshalJSON() ([]byte, error) {
	type alias Wallet
	return json.Marshal(struct {
		alias
		Balance             money.Reais `json:"balance"`
		BalanceCents        money.Cents `json:"balance_cents"`
		InitialBalance      money.Reais `json:"initial_balance"`
		InitialBalanceCents money.Cents `json:"initial_balance_cents"`
	}{
		alias:               alias(v),
		Balance:             v.Balance.Reais(),
		BalanceCents:        v.Balance,
		InitialBalance:      v.InitialBalance.Reais(),
		InitialBalanceCents: v.InitialBalance,
	})
}

func (v *Wallet) UnmarshalJSON(data []byte) error {
	type alias Wallet
	aux := struct {
		*alias
		Balance             *money.Reais `json:"balance"`
		BalanceCents        *money.Cents `json:"balance_cents"`
		InitialBalance      *money.Reais `json:"initial_balance"`
		InitialBalanceCents *money.Cents `json:"initial_balance_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	if err := money.Assign(&v.Balance, "balance", aux.Balance, aux.BalanceCents); err != nil {
		return err
	}
	return money.Assign(&v.InitialBalance, "initial_balance", aux.InitialBalance, aux.InitialBalanceCents)
}
