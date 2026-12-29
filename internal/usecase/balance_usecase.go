package usecase

import (
	"context"
	"fmt"
	"personal-finance/internal/domain/money"

	"personal-finance/internal/domain"
	"personal-finance/pkg/clock"

	"github.com/google/uuid"
)

type BalanceMovementRepository interface {
	FindByPeriod(ctx context.Context, period domain.Period) (domain.MovementList, error)
}

type BalanceEstimateRepository interface {
	FindCategoriesByMonth(ctx context.Context, month int, year int) ([]domain.EstimateCategories, error)
}

type Balance interface {
	CalculateBalance(ctx context.Context, period domain.Period) (domain.Balance, error)
}

type balanceUseCase struct {
	movementRepo BalanceMovementRepository
	estimateRepo BalanceEstimateRepository
}

func NewBalance(movementRepo BalanceMovementRepository, estimateRepo BalanceEstimateRepository) Balance {
	return balanceUseCase{
		movementRepo: movementRepo,
		estimateRepo: estimateRepo,
	}
}

func (uc balanceUseCase) CalculateBalance(ctx context.Context, period domain.Period) (domain.Balance, error) {
	if err := period.ValidateAt(clock.Now(ctx)); err != nil {
		return domain.Balance{}, fmt.Errorf("período inválido: %w", err)
	}

	movements, err := uc.movementRepo.FindByPeriod(ctx, period)
	if err != nil {
		return domain.Balance{}, fmt.Errorf("error finding movements: %w", err)
	}

	estimates, err := uc.estimateRepo.FindCategoriesByMonth(ctx, int(period.From.Month()), period.From.Year())
	if err != nil {
		return domain.Balance{}, fmt.Errorf("error finding estimates: %w", err)
	}

	operational := movements.GetOperationalMovements()

	estimateList := domain.EstimateCategoriesList(estimates)
	sumByCategoryMap := operational.GetExpenseMovements().GetPaidMovements().GetSumByCategory()
	estimatesByCategoryMap := estimateList.GetExpenseEstimates().GetEstimateByCategory()
	totalExpense := getBalanceSum(estimatesByCategoryMap, sumByCategoryMap, false)

	incomeSumByCategoryMap := operational.GetIncomeMovements().GetPaidMovements().GetSumByCategory()
	incomeEstimatesByCategoryMap := estimateList.GetIncomeEstimates().GetEstimateByCategory()
	totalIncome := getBalanceSum(incomeEstimatesByCategoryMap, incomeSumByCategoryMap, true)

	balance := domain.Balance{
		Expense: totalExpense,
		Income:  totalIncome,
	}
	balance.Consolidate()

	return balance, nil
}

// getBalanceSum applies estimate as ceiling for expenses (take min) and floor for income (take max).
func getBalanceSum(estimatesByCategoryMap, sumByCategoryMap map[uuid.UUID]money.Cents, isIncome bool) money.Cents {
	resultMap := make(map[uuid.UUID]money.Cents, len(estimatesByCategoryMap))
	for id, estimate := range estimatesByCategoryMap {
		resultMap[id] = estimate
	}

	for id, actual := range sumByCategoryMap {
		if estimate, ok := resultMap[id]; ok {
			if isIncome {
				if actual > estimate {
					resultMap[id] = actual
				}
			} else {
				if actual < estimate {
					resultMap[id] = actual
				}
			}
			continue
		}
		resultMap[id] = actual
	}

	var total money.Cents
	for _, amount := range resultMap {
		total += amount
	}
	return total
}
