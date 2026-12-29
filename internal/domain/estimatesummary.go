package domain

import (
	"github.com/google/uuid"
	"personal-finance/internal/domain/money"
)

type EstimateTotalsBucket struct {
	Budgeted     money.Cents `json:"budgeted_cents"`
	Realized     money.Cents `json:"realized_cents"`
	RealizedPaid money.Cents `json:"realized_paid_cents"`
	Consolidated money.Cents `json:"consolidated_cents"`
}

type EstimateSummaryTotals struct {
	Income        EstimateTotalsBucket `json:"income"`
	Expense       EstimateTotalsBucket `json:"expense"`
	PeriodBalance money.Cents          `json:"period_balance_cents"`
}

type EstimateSummarySubCategory struct {
	SubEstimateID   *uuid.UUID  `json:"sub_estimate_id"`
	SubCategoryID   *uuid.UUID  `json:"sub_category_id"`
	SubCategoryName string      `json:"sub_category_name"`
	IsPlanned       bool        `json:"is_planned"`
	Budgeted        money.Cents `json:"budgeted_cents"`
	Realized        money.Cents `json:"realized_cents"`
	RealizedPaid    money.Cents `json:"realized_paid_cents"`
	Result          money.Cents `json:"result_cents"`
	Progress        *float64    `json:"progress"`
}

type EstimateSummaryCategory struct {
	EstimateID    *uuid.UUID                   `json:"estimate_id"`
	CategoryID    *uuid.UUID                   `json:"category_id"`
	CategoryName  string                       `json:"category_name"`
	IsIncome      bool                         `json:"is_income"`
	IsPlanned     bool                         `json:"is_planned"`
	Budgeted      money.Cents                  `json:"budgeted_cents"`
	Realized      money.Cents                  `json:"realized_cents"`
	RealizedPaid  money.Cents                  `json:"realized_paid_cents"`
	Result        money.Cents                  `json:"result_cents"`
	Progress      *float64                     `json:"progress"`
	SubCategories []EstimateSummarySubCategory `json:"subcategories"`
}

type EstimateSummary struct {
	Month      int                       `json:"month"`
	Year       int                       `json:"year"`
	Totals     EstimateSummaryTotals     `json:"totals"`
	Categories []EstimateSummaryCategory `json:"categories"`
}
