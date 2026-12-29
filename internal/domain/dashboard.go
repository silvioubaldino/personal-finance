package domain

import (
	"encoding/json"
	"github.com/google/uuid"
	"personal-finance/internal/domain/money"
)

type (
	DashboardSummary struct {
		MonthlySeries              []MonthlyPoint           `json:"monthly_series"`
		CurrentMonth               BudgetComparison         `json:"current_month"`
		CreditCardInvoices         CreditCardInvoiceSummary `json:"credit_card_invoices"`
		ExpenseWeekdayDistribution []ExpenseWeekdayPoint    `json:"expense_weekday_distribution"`
		ExpenseByCategory          []CategoryExpensePoint   `json:"expense_by_category"`
		KPIs                       DashboardKPIs            `json:"kpis"`
	}

	MonthlyPoint struct {
		Month   int         `json:"month"`
		Year    int         `json:"year"`
		Income  money.Cents `json:"income"`
		Expense money.Cents `json:"expense"`
		Net     money.Cents `json:"net"`
	}

	BudgetComparison struct {
		Month  int             `json:"month"`
		Year   int             `json:"year"`
		Budget DashboardBudget `json:"budget"`
	}

	DashboardBudget struct {
		Income  BudgetLine `json:"income"`
		Expense BudgetLine `json:"expense"`
	}

	BudgetLine struct {
		Budgeted money.Cents `json:"budgeted"`
		Realized money.Cents `json:"realized"`
	}

	CreditCardInvoiceSummary struct {
		Cards  []CreditCardRef          `json:"cards"`
		Series []CreditCardInvoicePoint `json:"series"`
	}

	CreditCardRef struct {
		CreditCardID *uuid.UUID `json:"credit_card_id"`
		Name         string     `json:"name"`
		Color        string     `json:"color"`
	}

	CreditCardInvoicePoint struct {
		Month  int                      `json:"month"`
		Year   int                      `json:"year"`
		Total  money.Cents              `json:"total"`
		ByCard []CreditCardInvoiceSlice `json:"by_card"`
	}

	CreditCardInvoiceSlice struct {
		CreditCardID *uuid.UUID  `json:"credit_card_id"`
		Amount       money.Cents `json:"amount"`
	}

	ExpenseWeekdayPoint struct {
		Weekday    int     `json:"weekday"`
		Count      int     `json:"count"`
		Percentage float64 `json:"percentage"`
	}

	CategoryExpensePoint struct {
		CategoryID *uuid.UUID  `json:"category_id"`
		Name       string      `json:"name"`
		Color      string      `json:"color"`
		Total      money.Cents `json:"total"`
	}

	DashboardKPIs struct {
		TotalIncome  money.Cents `json:"total_income"`
		TotalExpense money.Cents `json:"total_expense"`
	}
)

func (v MonthlyPoint) MarshalJSON() ([]byte, error) {
	type alias MonthlyPoint
	return json.Marshal(struct {
		alias
		Income       money.Reais `json:"income"`
		IncomeCents  money.Cents `json:"income_cents"`
		Expense      money.Reais `json:"expense"`
		ExpenseCents money.Cents `json:"expense_cents"`
		Net          money.Reais `json:"net"`
		NetCents     money.Cents `json:"net_cents"`
	}{
		alias:        alias(v),
		Income:       v.Income.Reais(),
		IncomeCents:  v.Income,
		Expense:      v.Expense.Reais(),
		ExpenseCents: v.Expense,
		Net:          v.Net.Reais(),
		NetCents:     v.Net,
	})
}

func (v *MonthlyPoint) UnmarshalJSON(data []byte) error {
	type alias MonthlyPoint
	aux := struct {
		*alias
		Income       *money.Reais `json:"income"`
		IncomeCents  *money.Cents `json:"income_cents"`
		Expense      *money.Reais `json:"expense"`
		ExpenseCents *money.Cents `json:"expense_cents"`
		Net          *money.Reais `json:"net"`
		NetCents     *money.Cents `json:"net_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	if err := money.Assign(&v.Income, "income", aux.Income, aux.IncomeCents); err != nil {
		return err
	}
	if err := money.Assign(&v.Expense, "expense", aux.Expense, aux.ExpenseCents); err != nil {
		return err
	}
	return money.Assign(&v.Net, "net", aux.Net, aux.NetCents)
}

func (v BudgetLine) MarshalJSON() ([]byte, error) {
	type alias BudgetLine
	return json.Marshal(struct {
		alias
		Budgeted      money.Reais `json:"budgeted"`
		BudgetedCents money.Cents `json:"budgeted_cents"`
		Realized      money.Reais `json:"realized"`
		RealizedCents money.Cents `json:"realized_cents"`
	}{
		alias:         alias(v),
		Budgeted:      v.Budgeted.Reais(),
		BudgetedCents: v.Budgeted,
		Realized:      v.Realized.Reais(),
		RealizedCents: v.Realized,
	})
}

func (v *BudgetLine) UnmarshalJSON(data []byte) error {
	type alias BudgetLine
	aux := struct {
		*alias
		Budgeted      *money.Reais `json:"budgeted"`
		BudgetedCents *money.Cents `json:"budgeted_cents"`
		Realized      *money.Reais `json:"realized"`
		RealizedCents *money.Cents `json:"realized_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	if err := money.Assign(&v.Budgeted, "budgeted", aux.Budgeted, aux.BudgetedCents); err != nil {
		return err
	}
	return money.Assign(&v.Realized, "realized", aux.Realized, aux.RealizedCents)
}

func (v CreditCardInvoicePoint) MarshalJSON() ([]byte, error) {
	type alias CreditCardInvoicePoint
	return json.Marshal(struct {
		alias
		Total      money.Reais `json:"total"`
		TotalCents money.Cents `json:"total_cents"`
	}{
		alias:      alias(v),
		Total:      v.Total.Reais(),
		TotalCents: v.Total,
	})
}

func (v *CreditCardInvoicePoint) UnmarshalJSON(data []byte) error {
	type alias CreditCardInvoicePoint
	aux := struct {
		*alias
		Total      *money.Reais `json:"total"`
		TotalCents *money.Cents `json:"total_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	return money.Assign(&v.Total, "total", aux.Total, aux.TotalCents)
}

func (v CreditCardInvoiceSlice) MarshalJSON() ([]byte, error) {
	type alias CreditCardInvoiceSlice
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

func (v *CreditCardInvoiceSlice) UnmarshalJSON(data []byte) error {
	type alias CreditCardInvoiceSlice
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

func (v CategoryExpensePoint) MarshalJSON() ([]byte, error) {
	type alias CategoryExpensePoint
	return json.Marshal(struct {
		alias
		Total      money.Reais `json:"total"`
		TotalCents money.Cents `json:"total_cents"`
	}{
		alias:      alias(v),
		Total:      v.Total.Reais(),
		TotalCents: v.Total,
	})
}

func (v *CategoryExpensePoint) UnmarshalJSON(data []byte) error {
	type alias CategoryExpensePoint
	aux := struct {
		*alias
		Total      *money.Reais `json:"total"`
		TotalCents *money.Cents `json:"total_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	return money.Assign(&v.Total, "total", aux.Total, aux.TotalCents)
}

func (v DashboardKPIs) MarshalJSON() ([]byte, error) {
	type alias DashboardKPIs
	return json.Marshal(struct {
		alias
		TotalIncome       money.Reais `json:"total_income"`
		TotalIncomeCents  money.Cents `json:"total_income_cents"`
		TotalExpense      money.Reais `json:"total_expense"`
		TotalExpenseCents money.Cents `json:"total_expense_cents"`
	}{
		alias:             alias(v),
		TotalIncome:       v.TotalIncome.Reais(),
		TotalIncomeCents:  v.TotalIncome,
		TotalExpense:      v.TotalExpense.Reais(),
		TotalExpenseCents: v.TotalExpense,
	})
}

func (v *DashboardKPIs) UnmarshalJSON(data []byte) error {
	type alias DashboardKPIs
	aux := struct {
		*alias
		TotalIncome       *money.Reais `json:"total_income"`
		TotalIncomeCents  *money.Cents `json:"total_income_cents"`
		TotalExpense      *money.Reais `json:"total_expense"`
		TotalExpenseCents *money.Cents `json:"total_expense_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	if err := money.Assign(&v.TotalIncome, "total_income", aux.TotalIncome, aux.TotalIncomeCents); err != nil {
		return err
	}
	return money.Assign(&v.TotalExpense, "total_expense", aux.TotalExpense, aux.TotalExpenseCents)
}
