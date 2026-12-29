package output

import (
	"personal-finance/internal/domain"
	"personal-finance/internal/domain/money"

	"github.com/google/uuid"
)

type EstimateTotalsBucketOutput struct {
	Budgeted          money.Reais `json:"budgeted"`
	BudgetedCents     money.Cents `json:"budgeted_cents"`
	Realized          money.Reais `json:"realized"`
	RealizedCents     money.Cents `json:"realized_cents"`
	RealizedPaid      money.Reais `json:"realized_paid"`
	RealizedPaidCents money.Cents `json:"realized_paid_cents"`
	Consolidated      money.Reais `json:"consolidated"`
	ConsolidatedCents money.Cents `json:"consolidated_cents"`
}

type EstimateSummaryTotalsOutput struct {
	Income             EstimateTotalsBucketOutput `json:"income"`
	Expense            EstimateTotalsBucketOutput `json:"expense"`
	PeriodBalance      money.Reais                `json:"period_balance"`
	PeriodBalanceCents money.Cents                `json:"period_balance_cents"`
}

type EstimateSummarySubCategoryOutput struct {
	SubEstimateID     *uuid.UUID  `json:"sub_estimate_id"`
	SubCategoryID     *uuid.UUID  `json:"sub_category_id"`
	SubCategoryName   string      `json:"sub_category_name"`
	IsPlanned         bool        `json:"is_planned"`
	Budgeted          money.Reais `json:"budgeted"`
	BudgetedCents     money.Cents `json:"budgeted_cents"`
	Realized          money.Reais `json:"realized"`
	RealizedCents     money.Cents `json:"realized_cents"`
	RealizedPaid      money.Reais `json:"realized_paid"`
	RealizedPaidCents money.Cents `json:"realized_paid_cents"`
	Result            money.Reais `json:"result"`
	ResultCents       money.Cents `json:"result_cents"`
	Progress          *float64    `json:"progress"`
}

type EstimateSummaryCategoryOutput struct {
	EstimateID        *uuid.UUID                         `json:"estimate_id"`
	CategoryID        *uuid.UUID                         `json:"category_id"`
	CategoryName      string                             `json:"category_name"`
	IsIncome          bool                               `json:"is_income"`
	IsPlanned         bool                               `json:"is_planned"`
	Budgeted          money.Reais                        `json:"budgeted"`
	BudgetedCents     money.Cents                        `json:"budgeted_cents"`
	Realized          money.Reais                        `json:"realized"`
	RealizedCents     money.Cents                        `json:"realized_cents"`
	RealizedPaid      money.Reais                        `json:"realized_paid"`
	RealizedPaidCents money.Cents                        `json:"realized_paid_cents"`
	Result            money.Reais                        `json:"result"`
	ResultCents       money.Cents                        `json:"result_cents"`
	Progress          *float64                           `json:"progress"`
	SubCategories     []EstimateSummarySubCategoryOutput `json:"subcategories"`
}

type EstimateSummaryOutput struct {
	Month      int                             `json:"month"`
	Year       int                             `json:"year"`
	Totals     EstimateSummaryTotalsOutput     `json:"totals"`
	Categories []EstimateSummaryCategoryOutput `json:"categories"`
}

func ToEstimateSummaryOutput(input domain.EstimateSummary) EstimateSummaryOutput {
	categories := make([]EstimateSummaryCategoryOutput, len(input.Categories))
	for i, category := range input.Categories {
		categories[i] = toEstimateSummaryCategoryOutput(category)
	}

	return EstimateSummaryOutput{
		Month: input.Month,
		Year:  input.Year,
		Totals: EstimateSummaryTotalsOutput{
			Income:             toEstimateTotalsBucketOutput(input.Totals.Income),
			Expense:            toEstimateTotalsBucketOutput(input.Totals.Expense),
			PeriodBalance:      input.Totals.PeriodBalance.Reais(),
			PeriodBalanceCents: input.Totals.PeriodBalance,
		},
		Categories: categories,
	}
}

func toEstimateTotalsBucketOutput(input domain.EstimateTotalsBucket) EstimateTotalsBucketOutput {
	return EstimateTotalsBucketOutput{
		Budgeted:          input.Budgeted.Reais(),
		BudgetedCents:     input.Budgeted,
		Realized:          input.Realized.Reais(),
		RealizedCents:     input.Realized,
		RealizedPaid:      input.RealizedPaid.Reais(),
		RealizedPaidCents: input.RealizedPaid,
		Consolidated:      input.Consolidated.Reais(),
		ConsolidatedCents: input.Consolidated,
	}
}

func toEstimateSummaryCategoryOutput(input domain.EstimateSummaryCategory) EstimateSummaryCategoryOutput {
	subCategories := make([]EstimateSummarySubCategoryOutput, len(input.SubCategories))
	for i, subCategory := range input.SubCategories {
		subCategories[i] = toEstimateSummarySubCategoryOutput(subCategory)
	}

	return EstimateSummaryCategoryOutput{
		EstimateID:        input.EstimateID,
		CategoryID:        input.CategoryID,
		CategoryName:      input.CategoryName,
		IsIncome:          input.IsIncome,
		IsPlanned:         input.IsPlanned,
		Budgeted:          input.Budgeted.Reais(),
		BudgetedCents:     input.Budgeted,
		Realized:          input.Realized.Reais(),
		RealizedCents:     input.Realized,
		RealizedPaid:      input.RealizedPaid.Reais(),
		RealizedPaidCents: input.RealizedPaid,
		Result:            input.Result.Reais(),
		ResultCents:       input.Result,
		Progress:          input.Progress,
		SubCategories:     subCategories,
	}
}

func toEstimateSummarySubCategoryOutput(input domain.EstimateSummarySubCategory) EstimateSummarySubCategoryOutput {
	return EstimateSummarySubCategoryOutput{
		SubEstimateID:     input.SubEstimateID,
		SubCategoryID:     input.SubCategoryID,
		SubCategoryName:   input.SubCategoryName,
		IsPlanned:         input.IsPlanned,
		Budgeted:          input.Budgeted.Reais(),
		BudgetedCents:     input.Budgeted,
		Realized:          input.Realized.Reais(),
		RealizedCents:     input.Realized,
		RealizedPaid:      input.RealizedPaid.Reais(),
		RealizedPaidCents: input.RealizedPaid,
		Result:            input.Result.Reais(),
		ResultCents:       input.Result,
		Progress:          input.Progress,
	}
}
