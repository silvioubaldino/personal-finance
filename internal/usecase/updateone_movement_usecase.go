package usecase

import (
	"context"
	"errors"
	"fmt"
	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/repository"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (u *Movement) UpdateOne(ctx context.Context, id uuid.UUID, newMovement domain.Movement) (domain.Movement, error) {
	if newMovement.Date == nil {
		return domain.Movement{}, fmt.Errorf("error updating movement: %w", ErrDateRequired)
	}

	err := u.validateSubCategory(ctx, newMovement.SubCategoryID, newMovement.CategoryID)
	if err != nil {
		return domain.Movement{}, err
	}

	result := domain.Movement{}
	err = u.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		existingMovement, err := u.movementRepo.FindByID(ctx, id)
		if err != nil {
			if !errors.Is(err, repository.ErrMovementNotFound) {
				return err
			}

			recurrent, err := u.recurrentRepo.FindByID(ctx, id)
			if err != nil {
				return err
			}

			newFromRecurrent := domain.FromRecurrentMovement(recurrent, *newMovement.Date)
			newMovement = update(newMovement, newFromRecurrent)
		}

		if existingMovement.TypePayment == domain.TypePaymentInternalTransfer {
			return ErrTransferMustUsePairEndpoint
		}

		if existingMovement.IsCreditCardMovement() {
			err = u.adjustCreditCardPurchase(ctx, tx, &existingMovement, &newMovement)
			if err != nil {
				return err
			}
		} else if existingMovement.ID != nil {
			existingMovement, err = u.movementRepo.FindByIDForUpdate(ctx, tx, id)
			if err != nil {
				return err
			}
		}

		if existingMovement.RecurrentID != nil || newMovement.RecurrentID != nil {
			if newMovement.RecurrentID == nil {
				newMovement.RecurrentID = existingMovement.RecurrentID
			}
			err = u.handleRecurrent(ctx, tx, *newMovement.RecurrentID, newMovement)
			if err != nil {
				return err
			}
		}

		if existingMovement.ID == nil {
			result, err = u.movementRepo.Add(ctx, tx, newMovement)
			if err != nil {
				return err
			}
			return nil
		}

		if existingMovement.IsPaid {
			err = u.handlePaid(ctx, tx, existingMovement, newMovement)
			if err != nil {
				return err
			}
		}

		result, err = u.movementRepo.Update(ctx, tx, id, newMovement)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return domain.Movement{}, err
	}

	return result, nil
}

func (u *Movement) handleRecurrent(ctx context.Context, tx *gorm.DB, id uuid.UUID, newMovement domain.Movement) error {
	recurrent, err := u.recurrentRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}

	newRecurrent := recurrent

	endDate := domain.SetMonthYear(*recurrent.InitialDate, newMovement.Date.Month()-1, newMovement.Date.Year())
	recurrent.EndDate = &endDate
	if recurrent.EndDate.Before(*recurrent.InitialDate) {
		// TODO delete recurrent
		recurrent.EndDate = recurrent.InitialDate
	}

	_, err = u.recurrentRepo.Update(ctx, tx, &id, recurrent)
	if err != nil {
		return err
	}

	newInitialDate := domain.SetMonthYear(*newRecurrent.InitialDate, newMovement.Date.Month()+1, newMovement.Date.Year())
	newRecurrent.InitialDate = &newInitialDate

	created, err := u.recurrentRepo.Add(ctx, tx, newRecurrent)
	if err != nil {
		return err
	}

	err = u.movementRepo.ReassignRecurrentIDFrom(ctx, tx, id, *created.ID, startOfNextMonth(*newMovement.Date))
	if err != nil {
		return fmt.Errorf("error moving following movements to new recurrent: %w", err)
	}

	return nil
}

func (u *Movement) handlePaid(ctx context.Context, tx *gorm.DB, existingMovement, newMovement domain.Movement) error {
	idDiffWallet := existingMovement.WalletID != nil && newMovement.WalletID != nil && *existingMovement.WalletID != *newMovement.WalletID
	isDiffAmount := existingMovement.Amount != newMovement.Amount && newMovement.Amount != 0

	if idDiffWallet {
		changes := deltaSet{*existingMovement.WalletID: existingMovement.ReverseAmount(), *newMovement.WalletID: newMovement.Amount}
		for _, walletID := range changes.sortedIDs() {
			if err := u.walletRepo.AddBalance(ctx, tx, &walletID, changes[walletID]); err != nil {
				return err
			}
		}
		return nil
	}

	if isDiffAmount {
		diff := newMovement.Amount - existingMovement.Amount

		err := u.walletRepo.AddBalance(ctx, tx, existingMovement.WalletID, diff)
		if err != nil {
			return err
		}
		return nil
	}
	return nil
}

func (u *Movement) adjustCreditCardPurchase(
	ctx context.Context,
	tx *gorm.DB,
	existingMovement, newMovement *domain.Movement,
) error {
	target, err := u.resolveTargetInvoice(ctx, existingMovement, newMovement)
	if err != nil {
		return err
	}

	ledger := newCardLedger()
	if err := u.handleCreditCardMovementUpdate(ctx, tx, ledger, existingMovement, newMovement, target); err != nil {
		return err
	}

	return ledger.apply(ctx, tx, u.invoiceRepo, u.creditCardRepo)
}

func (u *Movement) resolveTargetInvoice(
	ctx context.Context,
	existingMovement, newMovement *domain.Movement,
) (*domain.Invoice, error) {
	if existingMovement.IsPaid {
		return nil, errFrozenPurchase()
	}

	if newMovement.IsPaid {
		return nil, ErrCreditMovementShouldNotBePaid
	}

	invoice, err := u.invoiceRepo.FindByID(ctx, *existingMovement.CreditCardInfo.InvoiceID)
	if err != nil {
		return nil, fmt.Errorf("error finding invoice: %w", err)
	}

	if invoice.IsPaid {
		return nil, errFrozenPurchase()
	}

	if newMovement.Date == nil || existingMovement.Date == nil || newMovement.Date.Equal(*existingMovement.Date) {
		return nil, nil
	}

	found, err := u.invoiceUseCase.FindOrCreateInvoiceForMovement(
		ctx, nil, existingMovement.CreditCardInfo.CreditCardID, *newMovement.Date,
	)
	if err != nil {
		return nil, fmt.Errorf("error finding/creating invoice: %w", err)
	}

	if found.ID == nil || *found.ID == *invoice.ID {
		return nil, nil
	}

	return &found, nil
}

func (u *Movement) handleCreditCardMovementUpdate(
	ctx context.Context,
	tx *gorm.DB,
	ledger *cardLedger,
	existingMovement, newMovement *domain.Movement,
	target *domain.Invoice,
) error {
	ids := []uuid.UUID{*existingMovement.CreditCardInfo.InvoiceID}
	if target != nil {
		ids = append(ids, *target.ID)
	}
	if err := ledger.lock(ctx, tx, u.invoiceRepo, ids...); err != nil {
		return err
	}

	locked, err := u.movementRepo.FindByIDForUpdate(ctx, tx, *existingMovement.ID)
	if err != nil {
		return fmt.Errorf("error finding movement: %w", err)
	}
	*existingMovement = locked

	if existingMovement.IsPaid {
		return errFrozenPurchase()
	}

	invoiceID := *existingMovement.CreditCardInfo.InvoiceID
	if err := ledger.lock(ctx, tx, u.invoiceRepo, invoiceID); err != nil {
		return err
	}

	if ledger.locked[invoiceID].IsPaid {
		return errFrozenPurchase()
	}

	newAmount := existingMovement.Amount
	if newMovement.Amount != 0 {
		newAmount = newMovement.Amount
	}
	delta := newAmount - existingMovement.Amount

	if delta != 0 {
		if err := u.validateCreditLimit(ctx, existingMovement.CreditCardInfo.CreditCardID, delta); err != nil {
			return err
		}
		ledger.limits[*existingMovement.CreditCardInfo.CreditCardID] += delta
	}

	if target == nil || *target.ID == invoiceID {
		ledger.amounts[invoiceID] += delta
		return nil
	}

	if ledger.locked[*target.ID].IsPaid {
		return errFrozenPurchase()
	}

	ledger.amounts[invoiceID] -= existingMovement.Amount
	ledger.amounts[*target.ID] += newAmount

	info := *existingMovement.CreditCardInfo
	info.InvoiceID = target.ID
	newMovement.CreditCardInfo = &info

	return nil
}

func update(newMovement, movementFound domain.Movement) domain.Movement {
	if newMovement.Description != "" && newMovement.Description != movementFound.Description {
		movementFound.Description = newMovement.Description
	}
	if newMovement.Amount != 0 && newMovement.Amount != movementFound.Amount {
		movementFound.Amount = newMovement.Amount
	}
	if newMovement.Date != nil && *newMovement.Date != *movementFound.Date {
		movementFound.Date = newMovement.Date
	}
	if newMovement.WalletID != nil && *newMovement.WalletID != *movementFound.WalletID {
		movementFound.WalletID = newMovement.WalletID
	}
	if newMovement.TypePayment != "" && newMovement.TypePayment != movementFound.TypePayment {
		movementFound.TypePayment = newMovement.TypePayment
	}
	if newMovement.CategoryID != nil && *newMovement.CategoryID != *movementFound.CategoryID {
		movementFound.CategoryID = newMovement.CategoryID
	}
	if newMovement.SubCategoryID != nil && (movementFound.SubCategoryID == nil || *newMovement.SubCategoryID != *movementFound.SubCategoryID) {
		movementFound.SubCategoryID = newMovement.SubCategoryID
	}
	return movementFound
}
