package domain

import (
	"encoding/json"
	"errors"
	"personal-finance/internal/domain/money"
	"time"
)

type Balance struct {
	Expense       money.Cents `json:"expense"`
	Income        money.Cents `json:"income"`
	PeriodBalance money.Cents `json:"period_balance"`
}

type Period struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

func (b *Balance) Consolidate() {
	b.PeriodBalance = b.Income + b.Expense
}

func (p *Period) Validate() error {
	return p.ValidateAt(time.Now())
}

func (p *Period) ValidateAt(now time.Time) error {
	if p.From == p.To {
		return errors.New("date must be informed")
	}

	if p.From.IsZero() {
		p.From = now
	}
	if p.To.IsZero() {
		p.To = now
	}

	if p.From.After(p.To) {
		return errors.New("'from' must be before 'to'")
	}

	return nil
}

func (v Balance) MarshalJSON() ([]byte, error) {
	type alias Balance
	return json.Marshal(struct {
		alias
		Expense            money.Reais `json:"expense"`
		ExpenseCents       money.Cents `json:"expense_cents"`
		Income             money.Reais `json:"income"`
		IncomeCents        money.Cents `json:"income_cents"`
		PeriodBalance      money.Reais `json:"period_balance"`
		PeriodBalanceCents money.Cents `json:"period_balance_cents"`
	}{
		alias:              alias(v),
		Expense:            v.Expense.Reais(),
		ExpenseCents:       v.Expense,
		Income:             v.Income.Reais(),
		IncomeCents:        v.Income,
		PeriodBalance:      v.PeriodBalance.Reais(),
		PeriodBalanceCents: v.PeriodBalance,
	})
}

func (v *Balance) UnmarshalJSON(data []byte) error {
	type alias Balance
	aux := struct {
		*alias
		Expense            *money.Reais `json:"expense"`
		ExpenseCents       *money.Cents `json:"expense_cents"`
		Income             *money.Reais `json:"income"`
		IncomeCents        *money.Cents `json:"income_cents"`
		PeriodBalance      *money.Reais `json:"period_balance"`
		PeriodBalanceCents *money.Cents `json:"period_balance_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	if err := money.Assign(&v.Expense, "expense", aux.Expense, aux.ExpenseCents); err != nil {
		return err
	}
	if err := money.Assign(&v.Income, "income", aux.Income, aux.IncomeCents); err != nil {
		return err
	}
	return money.Assign(&v.PeriodBalance, "period_balance", aux.PeriodBalance, aux.PeriodBalanceCents)
}
