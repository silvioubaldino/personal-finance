package domain

import (
	"encoding/json"
	"personal-finance/internal/domain/money"
	"time"

	"github.com/google/uuid"
)

type EstimateSubCategories struct {
	ID                 *uuid.UUID  `json:"id" gorm:"primaryKey"`
	SubCategoryID      *uuid.UUID  `json:"sub_category_id"`
	SubCategoryName    string      `json:"sub_category_name"`
	EstimateCategoryID *uuid.UUID  `json:"estimate_category_id"`
	Month              time.Month  `json:"month"`
	Year               int         `json:"year"`
	Amount             money.Cents `json:"amount"`
	UserID             string      `json:"user_id"`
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
