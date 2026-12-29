package model

import (
	"encoding/json"
	"errors"
	"personal-finance/internal/domain/money"
	"regexp"
	"time"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
)

type (
	Wallet struct {
		ID             *uuid.UUID  `json:"id,omitempty" gorm:"primaryKey"`
		Description    string      `json:"description,omitempty"`
		Balance        money.Cents `json:"balance" gorm:"column:balance_cents"`
		UserID         string      `json:"user_id"`
		InitialBalance money.Cents `json:"initial_balance" gorm:"column:initial_balance_cents"`
		InitialDate    time.Time   `json:"initial_date"`
		DateCreate     time.Time   `json:"date_create"`
		DateUpdate     time.Time   `json:"date_update"`
	}

	TypePayment string

	Category struct {
		ID            *uuid.UUID      `json:"id,omitempty" gorm:"primaryKey"`
		Description   string          `json:"description,omitempty"`
		UserID        string          `json:"user_id"`
		Color         string          `json:"color,omitempty"`
		IsIncome      bool            `json:"is_income"`
		SubCategories SubCategoryList `json:"sub_categories"`
		DateCreate    time.Time       `json:"date_create"`
		DateUpdate    time.Time       `json:"date_update"`
	}

	SubCategory struct {
		ID          *uuid.UUID `json:"id,omitempty" gorm:"primaryKey"`
		Description string     `json:"description,omitempty"`
		UserID      string     `json:"user_id"`
		CategoryID  *uuid.UUID `json:"category_id,omitempty"`
		DateCreate  time.Time  `json:"date_create"`
		DateUpdate  time.Time  `json:"date_update"`
	}

	SubCategoryList []SubCategory

	EstimateCategories struct {
		ID               *uuid.UUID  `json:"id" gorm:"primaryKey"`
		CategoryID       *uuid.UUID  `json:"category_id"`
		CategoryName     string      `json:"category_name"`
		IsCategoryIncome bool        `json:"is_category_income"`
		Month            time.Month  `json:"month"`
		Year             int         `json:"year"`
		Amount           money.Cents `json:"amount" gorm:"column:amount_cents"`
		UserID           string      `json:"user_id"`
	}

	EstimateCategoriesList []EstimateCategories

	EstimateSubCategories struct {
		ID                 *uuid.UUID  `json:"id" gorm:"primaryKey"`
		SubCategoryID      *uuid.UUID  `json:"sub_category_id"`
		SubCategoryName    string      `json:"sub_category_name"`
		EstimateCategoryID *uuid.UUID  `json:"estimate_category_id"`
		Month              time.Month  `json:"month"`
		Year               int         `json:"year"`
		Amount             money.Cents `json:"amount" gorm:"column:amount_cents"`
		UserID             string      `json:"user_id"`
	}

	Movement struct {
		ID            *uuid.UUID  `json:"id,omitempty" gorm:"primaryKey"`
		Description   string      `json:"description,omitempty"`
		Amount        money.Cents `json:"amount" gorm:"column:amount_cents"`
		Date          *time.Time  `json:"date"`
		UserID        string      `json:"user_id"`
		IsPaid        bool        `json:"is_paid"`
		IsRecurrent   bool        `json:"is_recurrent"`
		RecurrentID   *uuid.UUID  `json:"recurrent_id"`
		WalletID      *uuid.UUID  `json:"wallet_id,omitempty"`
		Wallet        Wallet      `json:"wallets,omitempty"`
		TypePaymentID int         `json:"type_payment_id,omitempty"`
		TypePayment   TypePayment `json:"type_payment,omitempty"`
		CategoryID    *uuid.UUID  `json:"category_id,omitempty"`
		Category      Category    `json:"categories,omitempty"`
		SubCategoryID *uuid.UUID  `json:"sub_category_id,omitempty"`
		SubCategory   SubCategory `json:"sub_categories,omitempty"`
		DateCreate    time.Time   `json:"date_create"`
		DateUpdate    time.Time   `json:"date_update"`
	}

	MovementList []Movement

	RecurrentMovement struct {
		ID            *uuid.UUID  `json:"id,omitempty" gorm:"primaryKey"`
		Description   string      `json:"description,omitempty"`
		Amount        money.Cents `json:"amount" gorm:"column:amount_cents"`
		InitialDate   *time.Time  `json:"initial_date"`
		EndDate       *time.Time  `json:"end_date"`
		UserID        string      `json:"user_id"`
		CategoryID    *uuid.UUID  `json:"category_id,omitempty"`
		Category      Category    `json:"categories,omitempty"`
		SubCategoryID *uuid.UUID  `json:"sub_category_id,omitempty"`
		SubCategory   SubCategory `json:"sub_categories,omitempty"`
		WalletID      *uuid.UUID  `json:"wallet_id,omitempty"`
		Wallet        Wallet      `json:"wallets,omitempty"`
		TypePayment   string      `json:"type_payment,omitempty"`
	}

	Balance struct {
		Expense       money.Cents `json:"expense"`
		Income        money.Cents `json:"income"`
		PeriodBalance money.Cents `json:"period_balance"`
	}

	Period struct {
		From time.Time `json:"from"`
		To   time.Time `json:"to"`
	}
)

func (p *Period) Validate() error {
	now := time.Now()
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

func (c *Category) Validate() error {
	if c.Description == "" {
		return errors.New("description is required")
	}
	if c.Color != "" {
		match, _ := regexp.MatchString(`^#[0-9a-fA-F]{6}$`, c.Color)
		if !match {
			return errors.New("invalid color format")
		}
	}
	return nil
}

// GetOperationalMovements excludes internal transfers between the user's own wallets:
// they move money without representing real income/expense.
func (ml MovementList) GetOperationalMovements() MovementList {
	var operational MovementList
	for _, movement := range ml {
		if movement.TypePayment == TypePayment(domain.TypePaymentInternalTransfer) {
			continue
		}
		operational = append(operational, movement)
	}
	return operational
}

func (ml MovementList) GetPaidMovements() MovementList {
	var paidList MovementList
	for _, movement := range ml {
		if movement.IsPaid {
			paidList = append(paidList, movement)
		}
	}
	return paidList
}

func (ml MovementList) GetExpenseMovements() MovementList {
	var expenseList MovementList
	for _, movement := range ml {
		if movement.Amount < 0 {
			expenseList = append(expenseList, movement)
		}
	}
	return expenseList
}

func (ml MovementList) GetIncomeMovements() MovementList {
	var expenseList MovementList
	for _, movement := range ml {
		if movement.Amount > 0 {
			expenseList = append(expenseList, movement)
		}
	}
	return expenseList
}

func (ml MovementList) GetSumByCategory() map[*uuid.UUID]money.Cents {
	m := make(map[*uuid.UUID]money.Cents)
	for _, movement := range ml {
		if _, ok := m[movement.CategoryID]; !ok {
			m[movement.Category.ID] = movement.Amount
		} else {
			m[movement.Category.ID] += movement.Amount
		}
	}
	return m
}

func (el EstimateCategoriesList) GetEstimateByCategory() map[*uuid.UUID]money.Cents {
	m := make(map[*uuid.UUID]money.Cents)
	for _, estimate := range el {
		if _, ok := m[estimate.CategoryID]; !ok {
			m[estimate.CategoryID] = estimate.Amount
		} else {
			m[estimate.CategoryID] += estimate.Amount
		}
	}
	return m
}

func (el EstimateCategoriesList) GetExpenseEstimates() EstimateCategoriesList {
	var expenseList EstimateCategoriesList
	for _, estimate := range el {
		if estimate.Amount < 0 {
			expenseList = append(expenseList, estimate)
		}
	}
	return expenseList
}

func (el EstimateCategoriesList) GetIncomeEstimates() EstimateCategoriesList {
	var expenseList EstimateCategoriesList
	for _, estimate := range el {
		if estimate.Amount > 0 {
			expenseList = append(expenseList, estimate)
		}
	}
	return expenseList
}

func (b *Balance) Consolidate() {
	b.PeriodBalance = b.Income + b.Expense
}

func ToRecurrentMovement(movement Movement) RecurrentMovement {
	return RecurrentMovement{
		Description:   movement.Description,
		Amount:        movement.Amount,
		InitialDate:   movement.Date,
		UserID:        movement.UserID,
		CategoryID:    movement.CategoryID,
		SubCategoryID: movement.SubCategoryID,
		WalletID:      movement.WalletID,
		TypePayment:   string(movement.TypePayment),
	}
}

func FromRecurrentMovement(recurrent RecurrentMovement, date time.Time) Movement {
	monthDate := time.Date(
		date.Year(),
		date.Month(),
		recurrent.InitialDate.Day(),
		recurrent.InitialDate.Hour(),
		recurrent.InitialDate.Minute(),
		recurrent.InitialDate.Second(),
		recurrent.InitialDate.Nanosecond(),
		recurrent.InitialDate.Location(),
	)

	return Movement{
		Description:   recurrent.Description,
		Amount:        recurrent.Amount,
		Date:          &monthDate,
		UserID:        recurrent.UserID,
		IsRecurrent:   true,
		RecurrentID:   recurrent.ID,
		CategoryID:    recurrent.Category.ID,
		Category:      recurrent.Category,
		SubCategoryID: recurrent.SubCategory.ID,
		SubCategory:   recurrent.SubCategory,
		WalletID:      recurrent.Wallet.ID,
		Wallet:        recurrent.Wallet,
		TypePayment:   TypePayment(recurrent.TypePayment),
	}
}

func SetMonthYear(date time.Time, month time.Month, year int) time.Time {
	if month > 12 {
		month = month - 12
		year++
	}

	return time.Date(
		year,
		month,
		date.Day(),
		date.Hour(),
		date.Minute(),
		date.Second(),
		date.Nanosecond(),
		date.Location(),
	)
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

func (v EstimateCategories) MarshalJSON() ([]byte, error) {
	type alias EstimateCategories
	return json.Marshal(struct {
		alias
		Amount      money.Reais `json:"amount"`
		AmountCents money.Cents `json:"amount_cents"`
	}{
		alias:       alias(v),
		Amount:      v.Amount.Reais(),
		AmountCents: v.Amount,
	})
}

func (v *EstimateCategories) UnmarshalJSON(data []byte) error {
	type alias EstimateCategories
	aux := struct {
		*alias
		Amount      *money.Reais `json:"amount"`
		AmountCents *money.Cents `json:"amount_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	return money.Assign(&v.Amount, "amount", aux.Amount, aux.AmountCents)
}

func (v EstimateSubCategories) MarshalJSON() ([]byte, error) {
	type alias EstimateSubCategories
	return json.Marshal(struct {
		alias
		Amount      money.Reais `json:"amount"`
		AmountCents money.Cents `json:"amount_cents"`
	}{
		alias:       alias(v),
		Amount:      v.Amount.Reais(),
		AmountCents: v.Amount,
	})
}

func (v *EstimateSubCategories) UnmarshalJSON(data []byte) error {
	type alias EstimateSubCategories
	aux := struct {
		*alias
		Amount      *money.Reais `json:"amount"`
		AmountCents *money.Cents `json:"amount_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	return money.Assign(&v.Amount, "amount", aux.Amount, aux.AmountCents)
}

func (v Movement) MarshalJSON() ([]byte, error) {
	type alias Movement
	return json.Marshal(struct {
		alias
		Amount      money.Reais `json:"amount"`
		AmountCents money.Cents `json:"amount_cents"`
	}{
		alias:       alias(v),
		Amount:      v.Amount.Reais(),
		AmountCents: v.Amount,
	})
}

func (v *Movement) UnmarshalJSON(data []byte) error {
	type alias Movement
	aux := struct {
		*alias
		Amount      *money.Reais `json:"amount"`
		AmountCents *money.Cents `json:"amount_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	return money.Assign(&v.Amount, "amount", aux.Amount, aux.AmountCents)
}

func (v RecurrentMovement) MarshalJSON() ([]byte, error) {
	type alias RecurrentMovement
	return json.Marshal(struct {
		alias
		Amount      money.Reais `json:"amount"`
		AmountCents money.Cents `json:"amount_cents"`
	}{
		alias:       alias(v),
		Amount:      v.Amount.Reais(),
		AmountCents: v.Amount,
	})
}

func (v *RecurrentMovement) UnmarshalJSON(data []byte) error {
	type alias RecurrentMovement
	aux := struct {
		*alias
		Amount      *money.Reais `json:"amount"`
		AmountCents *money.Cents `json:"amount_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	return money.Assign(&v.Amount, "amount", aux.Amount, aux.AmountCents)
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
