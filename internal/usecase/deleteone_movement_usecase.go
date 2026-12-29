package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/repository"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (u *Movement) DeleteOne(ctx context.Context, id uuid.UUID, date time.Time) error {
	return u.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		existingMovement, err := u.movementRepo.FindByID(ctx, id)
		if err != nil {
			if !errors.Is(err, repository.ErrMovementNotFound) {
				return fmt.Errorf("error finding movement: %w", err)
			}

			return u.deleteRecurrentByID(ctx, tx, id, date)
		}

		if existingMovement.TypePayment == domain.TypePaymentInternalTransfer {
			return ErrTransferMustUsePairEndpoint
		}

		if existingMovement.IsCreditCardMovement() {
			return u.deleteCreditCardMovement(ctx, tx, id, &existingMovement)
		}

		existingMovement, err = u.movementRepo.FindByIDForUpdate(ctx, tx, id)
		if err != nil {
			return fmt.Errorf("error finding movement: %w", err)
		}

		if existingMovement.RecurrentID != nil {
			return u.deleteOneFromRecurrentChain(ctx, tx, id, &existingMovement, date)
		}

		return u.deleteRegularMovement(ctx, tx, id, &existingMovement)
	})
}

func (u *Movement) deleteCreditCardMovement(ctx context.Context, tx *gorm.DB, id uuid.UUID, movement *domain.Movement) error {
	if err := u.handleCreditCardMovementDelete(ctx, tx, movement); err != nil {
		return err
	}

	return u.movementRepo.Delete(ctx, tx, id)
}

func (u *Movement) deleteOneFromRecurrentChain(ctx context.Context, tx *gorm.DB, id uuid.UUID, movement *domain.Movement, date time.Time) error {
	recurrent, err := u.recurrentRepo.FindByID(ctx, *movement.RecurrentID)
	if err != nil {
		return fmt.Errorf("error finding recurrent movement: %w", err)
	}

	effectiveDate := date
	if effectiveDate.IsZero() {
		if movement.Date == nil {
			return ErrDateRequired
		}
		effectiveDate = *movement.Date
	}

	if movement.IsPaid {
		if err := u.walletRepo.AddBalance(ctx, tx, movement.WalletID, movement.ReverseAmount()); err != nil {
			return fmt.Errorf("error reverting wallet balance: %w", err)
		}
	}

	// Delete physical movement before operating on recurrent to avoid FK constraint violation
	if err := u.movementRepo.Delete(ctx, tx, id); err != nil {
		return fmt.Errorf("error deleting movement: %w", err)
	}

	return u.splitRecurrentChain(ctx, tx, &recurrent, effectiveDate)
}

func (u *Movement) deleteRegularMovement(ctx context.Context, tx *gorm.DB, id uuid.UUID, movement *domain.Movement) error {
	if movement.IsPaid {
		if err := u.walletRepo.AddBalance(ctx, tx, movement.WalletID, movement.ReverseAmount()); err != nil {
			return fmt.Errorf("error reverting wallet balance: %w", err)
		}
	}

	return u.movementRepo.Delete(ctx, tx, id)
}

func (u *Movement) deleteRecurrentByID(ctx context.Context, tx *gorm.DB, id uuid.UUID, date time.Time) error {
	recurrent, err := u.recurrentRepo.FindByID(ctx, id)
	if err != nil {
		return fmt.Errorf("error finding recurrent movement: %w", err)
	}

	if date.IsZero() {
		return ErrDateRequired
	}

	return u.splitRecurrentChain(ctx, tx, &recurrent, date)
}

func (u *Movement) splitRecurrentChain(ctx context.Context, tx *gorm.DB, recurrent *domain.RecurrentMovement, date time.Time) error {
	// endDate = last valid month (one before the deleted occurrence)
	endDate := domain.SetMonthYear(*recurrent.InitialDate, date.Month()-1, date.Year())
	// newInitialDate = first month of continuation (one after the deleted occurrence)
	newInitialDate := domain.SetMonthYear(*recurrent.InitialDate, date.Month()+1, date.Year())

	hasContinuation := recurrent.EndDate == nil || !newInitialDate.After(*recurrent.EndDate)

	var continuation domain.RecurrentMovement
	if hasContinuation {
		newRecurrent := *recurrent
		newRecurrent.ID = nil
		newRecurrent.InitialDate = &newInitialDate

		created, err := u.recurrentRepo.Add(ctx, tx, newRecurrent)
		if err != nil {
			return fmt.Errorf("error creating continuation recurrent: %w", err)
		}
		continuation = created
	}

	if endDate.Before(*recurrent.InitialDate) {
		// Deleting the first occurrence: the old recurrent goes away, so the occurrences already
		// materialized in later months move to the continuation instead of being discarded.
		if hasContinuation {
			if err := u.movementRepo.ReassignRecurrentID(ctx, tx, *recurrent.ID, *continuation.ID); err != nil {
				return fmt.Errorf("error moving movements to continuation recurrent: %w", err)
			}
		} else if err := u.movementRepo.DeleteAllByRecurrentID(ctx, tx, *recurrent.ID); err != nil {
			return fmt.Errorf("error deleting movements for recurrent: %w", err)
		}
		if err := u.recurrentRepo.Delete(ctx, tx, recurrent.ID); err != nil {
			return fmt.Errorf("error deleting recurrent: %w", err)
		}
		return nil
	}

	if hasContinuation {
		if err := u.movementRepo.ReassignRecurrentIDFrom(ctx, tx, *recurrent.ID, *continuation.ID, startOfNextMonth(date)); err != nil {
			return fmt.Errorf("error moving following movements to continuation recurrent: %w", err)
		}
	}

	updatedRecurrent := *recurrent
	updatedRecurrent.EndDate = &endDate

	if _, err := u.recurrentRepo.Update(ctx, tx, recurrent.ID, updatedRecurrent); err != nil {
		return fmt.Errorf("error updating recurrent end date: %w", err)
	}

	return nil
}

func startOfNextMonth(date time.Time) time.Time {
	return time.Date(date.Year(), date.Month()+1, 1, 0, 0, 0, 0, time.UTC)
}

func (u *Movement) handleCreditCardMovementDelete(
	ctx context.Context,
	tx *gorm.DB,
	existingMovement *domain.Movement,
) error {
	if existingMovement.IsPaid {
		return errFrozenPurchase()
	}

	if existingMovement.CreditCardInfo == nil || existingMovement.CreditCardInfo.InvoiceID == nil {
		return ErrUnsupportedMovementTypeV2
	}

	ledger := newCardLedger()
	invoiceID := *existingMovement.CreditCardInfo.InvoiceID
	if err := ledger.lock(ctx, tx, u.invoiceRepo, invoiceID); err != nil {
		return err
	}
	if ledger.locked[invoiceID].IsPaid {
		return errFrozenPurchase()
	}

	if err := u.chargeBackPurchase(ctx, tx, ledger, *existingMovement.ID); err != nil {
		return err
	}

	return ledger.apply(ctx, tx, u.invoiceRepo, u.creditCardRepo)
}

func (u *Movement) chargeBackPurchase(ctx context.Context, tx *gorm.DB, ledger *cardLedger, id uuid.UUID) error {
	locked, err := u.movementRepo.FindByIDForUpdate(ctx, tx, id)
	if err != nil {
		return fmt.Errorf("error finding movement: %w", err)
	}
	if locked.IsPaid {
		return errFrozenPurchase()
	}
	if locked.CreditCardInfo == nil || locked.CreditCardInfo.InvoiceID == nil {
		return ErrUnsupportedMovementTypeV2
	}

	invoiceID := *locked.CreditCardInfo.InvoiceID
	if err := ledger.lock(ctx, tx, u.invoiceRepo, invoiceID); err != nil {
		return err
	}
	if ledger.locked[invoiceID].IsPaid {
		return errFrozenPurchase()
	}

	ledger.amounts[invoiceID] -= locked.Amount
	ledger.limits[*locked.CreditCardInfo.CreditCardID] -= locked.Amount

	return nil
}
