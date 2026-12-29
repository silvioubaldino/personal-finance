package output

import (
	"personal-finance/internal/domain"
	"personal-finance/internal/domain/money"
)

type BalanceOutput struct {
	Expense            money.Reais `json:"expense"`
	ExpenseCents       money.Cents `json:"expense_cents"`
	Income             money.Reais `json:"income"`
	IncomeCents        money.Cents `json:"income_cents"`
	PeriodBalance      money.Reais `json:"period_balance"`
	PeriodBalanceCents money.Cents `json:"period_balance_cents"`
}

func ToBalanceOutput(input domain.Balance) BalanceOutput {
	return BalanceOutput{
		Expense:            input.Expense.Reais(),
		ExpenseCents:       input.Expense,
		Income:             input.Income.Reais(),
		IncomeCents:        input.Income,
		PeriodBalance:      input.PeriodBalance.Reais(),
		PeriodBalanceCents: input.PeriodBalance,
	}
}
