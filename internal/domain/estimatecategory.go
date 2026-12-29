package domain

import (
	"encoding/json"
	"personal-finance/internal/domain/money"
	"time"

	"github.com/google/uuid"
)

type EstimateCategories struct {
	ID               *uuid.UUID              `json:"id" gorm:"primaryKey"`
	CategoryID       *uuid.UUID              `json:"category_id"`
	CategoryName     string                  `json:"category_name"`
	IsCategoryIncome bool                    `json:"is_category_income"`
	Month            time.Month              `json:"month"`
	Year             int                     `json:"year"`
	Amount           money.Cents             `json:"amount"`
	UserID           string                  `json:"user_id"`
	SubCategories    []EstimateSubCategories `json:"estimates_sub_categories,omitempty" gorm:"-"`
}

type EstimateCategoriesList []EstimateCategories

func (el EstimateCategoriesList) GetEstimateByCategory() map[uuid.UUID]money.Cents {
	m := make(map[uuid.UUID]money.Cents)
	for _, estimate := range el {
		if estimate.CategoryID == nil {
			continue
		}
		m[*estimate.CategoryID] += estimate.Amount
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
