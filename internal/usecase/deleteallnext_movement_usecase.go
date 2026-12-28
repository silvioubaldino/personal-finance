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

func (u *Movement) DeleteAllNext(ctx context.Context, id uuid.UUID, date time.Time) error {
	return u.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		existingMovement, err := u.movementRepo.FindByID(ctx, id)
		if err != nil {
			if !errors.Is(err, repository.ErrMovementNotFound) {
				return fmt.Errorf("error finding movement: %w", err)
			}

			return u.truncateRecurrentByID(ctx, tx, id, date)
		}

		if existingMovement.TypePayment == domain.TypePaymentInternalTransfer {
			return ErrTransferMustUsePairEndpoint
		}

		if existingMovement.IsCreditCardMovement() {
			return u.deleteAllNextCreditCard(ctx, tx, id, &existingMovement)
		}

		existingMovement, err = u.movementRepo.FindByIDForUpdate(ctx, tx, id)
		if err != nil {
			return fmt.Errorf("error finding movement: %w", err)
		}

		if existingMovement.RecurrentID != nil {
			return u.deleteAllNextFromRecurrentChain(ctx, tx, &existingMovement, date)
		}

		return u.deleteRegularMovement(ctx, tx, id, &existingMovement)
	})
}

func (u *Movement) deleteAllNextCreditCard(ctx context.Context, tx *gorm.DB, id uuid.UUID, existingMovement *domain.Movement) error {
	if existingMovement.IsPaid {
		return errFrozenPurchase()
	}

	if !existingMovement.IsInstallmentMovement() {
		if err := u.handleCreditCardMovementDelete(ctx, tx, existingMovement); err != nil {
			return err
		}

		return u.movementRepo.Delete(ctx, tx, id)
	}

	return u.handleCreditCardDeleteAllNext(ctx, tx, existingMovement)
}

func (u *Movement) deleteAllNextFromRecurrentChain(ctx context.Context, tx *gorm.DB, movement *domain.Movement, date time.Time) error {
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

	balances := make(deltaSet)
	if movement.IsPaid {
		if err := u.revertBalanceLater(ctx, balances, movement); err != nil {
			return err
		}
	}

	// Delete physical movement before operating on recurrent to avoid FK constraint violation
	if err := u.movementRepo.Delete(ctx, tx, *movement.ID); err != nil {
		return fmt.Errorf("error deleting movement: %w", err)
	}

	if err := u.truncateRecurrentChain(ctx, tx, &recurrent, effectiveDate, movement.ID, balances); err != nil {
		return err
	}

	return balances.addBalances(ctx, tx, u.walletRepo)
}

func (u *Movement) revertBalanceLater(ctx context.Context, balances deltaSet, movement *domain.Movement) error {
	walletID, err := u.checkWalletBalance(ctx, movement.WalletID, movement.ReverseAmount())
	if err != nil {
		return fmt.Errorf("error reverting wallet balance: %w", err)
	}

	balances[*walletID] += movement.ReverseAmount()
	return nil
}

func (u *Movement) truncateRecurrentByID(ctx context.Context, tx *gorm.DB, id uuid.UUID, date time.Time) error {
	recurrent, err := u.recurrentRepo.FindByID(ctx, id)
	if err != nil {
		return fmt.Errorf("error finding recurrent movement: %w", err)
	}

	if date.IsZero() {
		return ErrDateRequired
	}

	balances := make(deltaSet)
	if err := u.truncateRecurrentChain(ctx, tx, &recurrent, date, nil, balances); err != nil {
		return err
	}

	return balances.addBalances(ctx, tx, u.walletRepo)
}

func (u *Movement) truncateRecurrentChain(ctx context.Context, tx *gorm.DB, recurrent *domain.RecurrentMovement, date time.Time, deletedID *uuid.UUID, balances deltaSet) error {
	if err := u.removeMaterializedFrom(ctx, tx, *recurrent.ID, date, deletedID, balances); err != nil {
		return err
	}

	// endDate = last valid month (one before the truncation point)
	endDate := domain.SetMonthYear(*recurrent.InitialDate, date.Month()-1, date.Year())

	if endDate.Before(*recurrent.InitialDate) {
		// Truncating from the first month — delete all movements and the entire recurrent chain
		if err := u.movementRepo.DeleteAllByRecurrentID(ctx, tx, *recurrent.ID); err != nil {
			return fmt.Errorf("error deleting movements for recurrent: %w", err)
		}
		return u.recurrentRepo.Delete(ctx, tx, recurrent.ID)
	}

	updatedRecurrent := *recurrent
	updatedRecurrent.EndDate = &endDate

	_, err := u.recurrentRepo.Update(ctx, tx, recurrent.ID, updatedRecurrent)
	if err != nil {
		return fmt.Errorf("error updating recurrent end date: %w", err)
	}

	return nil
}

func (u *Movement) handleCreditCardDeleteAllNext(
	ctx context.Context,
	tx *gorm.DB,
	existingMovement *domain.Movement,
) error {
	if existingMovement.CreditCardInfo == nil ||
		existingMovement.CreditCardInfo.InstallmentGroupID == nil ||
		existingMovement.CreditCardInfo.InstallmentNumber == nil {
		return ErrUnsupportedMovementTypeV2
	}

	installments, err := u.movementRepo.FindByInstallmentGroupFromNumber(
		ctx,
		*existingMovement.CreditCardInfo.InstallmentGroupID,
		*existingMovement.CreditCardInfo.InstallmentNumber,
	)
	if err != nil {
		return fmt.Errorf("error finding installments: %w", err)
	}

	invoiceIDs := make([]uuid.UUID, 0, len(installments))
	for _, installment := range installments {
		if installment.CreditCardInfo == nil || installment.CreditCardInfo.InvoiceID == nil {
			return ErrUnsupportedMovementTypeV2
		}
		invoiceIDs = append(invoiceIDs, *installment.CreditCardInfo.InvoiceID)
	}

	ledger := newCardLedger()
	if err := ledger.lock(ctx, tx, u.invoiceRepo, invoiceIDs...); err != nil {
		return err
	}
	for _, id := range invoiceIDs {
		if ledger.locked[id].IsPaid {
			return errFrozenPurchase()
		}
	}

	for _, installment := range installments {
		if err := u.chargeBackPurchase(ctx, tx, ledger, *installment.ID); err != nil {
			return err
		}
		if err := u.movementRepo.Delete(ctx, tx, *installment.ID); err != nil {
			return fmt.Errorf("error deleting installment: %w", err)
		}
	}

	return ledger.apply(ctx, tx, u.invoiceRepo, u.creditCardRepo)
}

// removeMaterializedFrom deletes the materialized movements of a recurrent chain dated
// from the month of date onwards, refunding the wallet for the ones already paid.
// deletedID is a movement already deleted in the same transaction (reads do not see it).
func (u *Movement) removeMaterializedFrom(ctx context.Context, tx *gorm.DB, recurrentID uuid.UUID, date time.Time, deletedID *uuid.UUID, balances deltaSet) error {
	movements, err := u.movementRepo.FindAllByRecurrentID(ctx, recurrentID)
	if err != nil {
		return fmt.Errorf("error finding movements for recurrent: %w", err)
	}

	for i := range movements {
		m := &movements[i]
		if m.ID == nil || (deletedID != nil && *m.ID == *deletedID) || m.IsCreditCardMovement() || !isInMonthOrAfter(m.Date, date) {
			continue
		}

		locked, err := u.movementRepo.FindByIDForUpdate(ctx, tx, *m.ID)
		if err != nil {
			return fmt.Errorf("error finding movement: %w", err)
		}

		if locked.IsPaid {
			if err := u.revertBalanceLater(ctx, balances, &locked); err != nil {
				return err
			}
		}

		if err := u.movementRepo.Delete(ctx, tx, *m.ID); err != nil {
			return fmt.Errorf("error deleting movement: %w", err)
		}
	}

	return nil
}

func isInMonthOrAfter(d *time.Time, ref time.Time) bool {
	if d == nil {
		return false
	}

	return d.Year()*12+int(d.Month()) >= ref.Year()*12+int(ref.Month())
}
