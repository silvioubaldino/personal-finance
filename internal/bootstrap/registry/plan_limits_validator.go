package registry

import (
	"context"

	"personal-finance/internal/infrastructure/repository"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/internal/usecase"
	"personal-finance/pkg/clock"
	"personal-finance/pkg/metrics"
)

type PlanLimitsValidator struct {
	walletRepo     *repository.WalletRepository
	creditCardRepo *repository.CreditCardRepository
	movementRepo   *repository.MovementRepository
	recurrentRepo  *repository.RecurrentMovementRepository
}

func NewPlanLimitsValidator(
	walletRepo *repository.WalletRepository,
	creditCardRepo *repository.CreditCardRepository,
	movementRepo *repository.MovementRepository,
	recurrentRepo *repository.RecurrentMovementRepository,
) *PlanLimitsValidator {
	return &PlanLimitsValidator{
		walletRepo:     walletRepo,
		creditCardRepo: creditCardRepo,
		movementRepo:   movementRepo,
		recurrentRepo:  recurrentRepo,
	}
}

func (v *PlanLimitsValidator) ValidateWalletCreation(ctx context.Context) error {
	auth, ok := authentication.AuthFromContext(ctx)
	if !ok {
		return usecase.ErrUnauthorized
	}

	if !auth.IsFree() {
		return nil
	}

	limits := authentication.GetFreePlanLimits()
	count, err := v.walletRepo.CountByUserID(ctx)
	if err != nil {
		return err
	}

	if count >= int64(limits.Wallets) {
		metrics.IncBusiness(ctx, "biz_plan_limit_hits_total", 1, metrics.String("limit_type", "wallet"))
		return usecase.ErrWalletLimitReached
	}

	return nil
}

func (v *PlanLimitsValidator) ValidateCreditCardCreation(ctx context.Context) error {
	auth, ok := authentication.AuthFromContext(ctx)
	if !ok {
		return usecase.ErrUnauthorized
	}

	if !auth.IsFree() {
		return nil
	}

	limits := authentication.GetFreePlanLimits()
	count, err := v.creditCardRepo.CountByUserID(ctx)
	if err != nil {
		return err
	}

	if count >= int64(limits.CreditCards) {
		metrics.IncBusiness(ctx, "biz_plan_limit_hits_total", 1, metrics.String("limit_type", "credit_card"))
		return usecase.ErrCreditCardLimitReached
	}

	return nil
}

func (v *PlanLimitsValidator) MovementUsageLimited(ctx context.Context) (bool, error) {
	auth, ok := authentication.AuthFromContext(ctx)
	if !ok {
		return false, usecase.ErrUnauthorized
	}

	return auth.IsFree(), nil
}

func (v *PlanLimitsValidator) CheckMovementUsage(used int64) error {
	if used >= int64(authentication.GetFreePlanLimits().MovementsPerMonth) {
		return usecase.ErrMovementLimitReached
	}

	return nil
}

func (v *PlanLimitsValidator) ValidateMovementCreation(ctx context.Context) error {
	limited, err := v.MovementUsageLimited(ctx)
	if err != nil || !limited {
		return err
	}

	now := clock.Now(ctx)
	count, err := v.movementRepo.CountByUserIDAndMonth(ctx, now.Year(), now.Month())
	if err != nil {
		return err
	}

	if err := v.CheckMovementUsage(count); err != nil {
		metrics.IncBusiness(ctx, "biz_plan_limit_hits_total", 1, metrics.String("limit_type", "movement"))
		return err
	}

	return nil
}

func (v *PlanLimitsValidator) ValidateRecurrenceCreation(ctx context.Context) error {
	auth, ok := authentication.AuthFromContext(ctx)
	if !ok {
		return usecase.ErrUnauthorized
	}

	if !auth.IsFree() {
		return nil
	}

	limits := authentication.GetFreePlanLimits()
	now := clock.Now(ctx)
	count, err := v.recurrentRepo.CountActiveByUserIDAndMonth(ctx, now.Year(), now.Month())
	if err != nil {
		return err
	}

	if count >= int64(limits.RecurrencesPerMonth) {
		metrics.IncBusiness(ctx, "biz_plan_limit_hits_total", 1, metrics.String("limit_type", "recurrence"))
		return usecase.ErrRecurrenceLimitReached
	}

	return nil
}
