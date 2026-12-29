package usecase

import (
	"context"
	"errors"
	"fmt"
	"personal-finance/internal/domain/money"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/repository"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (u *Movement) UpdateAllNext(ctx context.Context, id uuid.UUID, newMovement domain.Movement) (domain.Movement, error) {
	if newMovement.Date == nil {
		return domain.Movement{}, fmt.Errorf("error updating movements: %w", ErrDateRequired)
	}

	err := u.validateSubCategory(ctx, newMovement.SubCategoryID, newMovement.CategoryID)
	if err != nil {
		return domain.Movement{}, err
	}

	var result domain.Movement
	err = u.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		existingMovement, findErr := u.movementRepo.FindByID(ctx, id)
		if findErr != nil && !errors.Is(findErr, repository.ErrMovementNotFound) {
			return findErr
		}

		if existingMovement.TypePayment == domain.TypePaymentInternalTransfer {
			return ErrTransferMustUsePairEndpoint
		}

		if existingMovement.ID != nil && existingMovement.IsCreditCardMovement() && existingMovement.RecurrentID == nil {
			return u.updateAllNextCreditCard(ctx, tx, id, &existingMovement, newMovement, &result)
		}

		if existingMovement.ID != nil && !existingMovement.IsCreditCardMovement() {
			locked, err := u.movementRepo.FindByIDForUpdate(ctx, tx, id)
			if err != nil {
				return err
			}
			existingMovement = locked
		}

		recurrent, recErr := u.resolveRecurrent(ctx, &existingMovement, id)
		if recErr != nil {
			return recErr
		}

		if recurrent.ID != nil {
			return u.updateAllNextRecurrent(ctx, tx, &existingMovement, &recurrent, newMovement, &result)
		}

		if existingMovement.ID == nil {
			return fmt.Errorf("movement not found")
		}

		return u.updateSingleMovement(ctx, tx, id, &existingMovement, newMovement, &result)
	})
	if err != nil {
		return domain.Movement{}, err
	}

	return result, nil
}

func (u *Movement) resolveRecurrent(ctx context.Context, existingMovement *domain.Movement, id uuid.UUID) (domain.RecurrentMovement, error) {
	if existingMovement.ID != nil && existingMovement.RecurrentID != nil {
		recurrent, err := u.recurrentRepo.FindByID(ctx, *existingMovement.RecurrentID)
		if err != nil && !errors.Is(err, repository.ErrRecurrentMovementNotFound) {
			return domain.RecurrentMovement{}, fmt.Errorf("error finding recurrent: %w", err)
		}
		return recurrent, nil
	}

	if existingMovement.ID == nil {
		recurrent, err := u.recurrentRepo.FindByID(ctx, id)
		if err != nil {
			return domain.RecurrentMovement{}, fmt.Errorf("error finding recurrent: %w", err)
		}
		return recurrent, nil
	}

	return domain.RecurrentMovement{}, nil
}

func (u *Movement) updateAllNextRecurrent(
	ctx context.Context,
	tx *gorm.DB,
	existingMovement *domain.Movement,
	recurrent *domain.RecurrentMovement,
	newMovement domain.Movement,
	result *domain.Movement,
) error {
	// endDate = last valid month of old chain (one before the updated month)
	endDate := domain.SetMonthYear(*recurrent.InitialDate, newMovement.Date.Month()-1, newMovement.Date.Year())
	deletingOldChain := endDate.Before(*recurrent.InitialDate)

	// 1. Create new recurrent chain starting from the updated month
	newRecurrent := domain.ToRecurrentMovement(newMovement)
	newInitialDate := domain.SetMonthYear(*recurrent.InitialDate, newMovement.Date.Month(), newMovement.Date.Year())
	newRecurrent.InitialDate = &newInitialDate
	newRecurrent.EndDate = recurrent.EndDate

	createdRecurrent, err := u.recurrentRepo.Add(ctx, tx, newRecurrent)
	if err != nil {
		return fmt.Errorf("error creating new recurrent: %w", err)
	}

	ledger := newCardLedger()
	var following domain.MovementList

	// 2. Update or create the physical movement for the current month
	if existingMovement.ID != nil {
		if existingMovement.IsCreditCardMovement() {
			target, err := u.resolveTargetInvoice(ctx, existingMovement, &newMovement)
			if err != nil {
				return err
			}

			invoiceIDs := []uuid.UUID{*existingMovement.CreditCardInfo.InvoiceID}
			if target != nil {
				invoiceIDs = append(invoiceIDs, *target.ID)
			}
			if !deletingOldChain {
				following, err = u.findFollowingInChain(ctx, *recurrent.ID, *existingMovement.ID)
				if err != nil {
					return err
				}
				for _, m := range following {
					if m.CreditCardInfo != nil && m.CreditCardInfo.InvoiceID != nil {
						invoiceIDs = append(invoiceIDs, *m.CreditCardInfo.InvoiceID)
					}
				}
			}
			if err := ledger.lock(ctx, tx, u.invoiceRepo, invoiceIDs...); err != nil {
				return err
			}

			if err := u.handleCreditCardMovementUpdate(ctx, tx, ledger, existingMovement, &newMovement, target); err != nil {
				return err
			}
		} else if existingMovement.IsPaid {
			if err := u.handlePaid(ctx, tx, *existingMovement, newMovement); err != nil {
				return err
			}
		}

		newMovement.RecurrentID = createdRecurrent.ID
		updated, err := u.movementRepo.Update(ctx, tx, *existingMovement.ID, newMovement)
		if err != nil {
			return fmt.Errorf("error updating movement: %w", err)
		}
		*result = updated
	} else {
		*result = newMovement
	}

	// 2.1 Paid occurrences after the updated month keep their data, moved to the new chain
	if err := u.movePaidFollowingToChain(ctx, tx, *recurrent.ID, existingMovement.ID, *createdRecurrent.ID, *newMovement.Date); err != nil {
		return err
	}

	// 3. Update subsequent physical credit card movements in the old chain
	if existingMovement.IsCreditCardMovement() && !deletingOldChain && existingMovement.ID != nil {
		if err := u.updateFollowingCreditCardMovementsInChain(ctx, tx, ledger, following, *createdRecurrent.ID, newMovement.Amount); err != nil {
			return err
		}
	}

	if err := ledger.apply(ctx, tx, u.invoiceRepo, u.creditCardRepo); err != nil {
		return err
	}

	// 4. Retire old chain — current movement FK already updated, clean up any other orphaned movements
	if deletingOldChain {
		if err := u.movementRepo.DeleteAllByRecurrentID(ctx, tx, *recurrent.ID); err != nil {
			return fmt.Errorf("error deleting movements for old recurrent: %w", err)
		}
		if err := u.recurrentRepo.Delete(ctx, tx, recurrent.ID); err != nil {
			return fmt.Errorf("error deleting old recurrent: %w", err)
		}
	} else {
		updatedRecurrent := *recurrent
		updatedRecurrent.EndDate = &endDate

		_, err := u.recurrentRepo.Update(ctx, tx, recurrent.ID, updatedRecurrent)
		if err != nil {
			return fmt.Errorf("error updating recurrent end date: %w", err)
		}
	}

	return nil
}

func (u *Movement) movePaidFollowingToChain(
	ctx context.Context,
	tx *gorm.DB,
	oldRecurrentID uuid.UUID,
	excludeMovementID *uuid.UUID,
	newRecurrentID uuid.UUID,
	from time.Time,
) error {
	movements, err := u.movementRepo.FindAllByRecurrentID(ctx, oldRecurrentID)
	if err != nil {
		return fmt.Errorf("error finding paid movements in chain: %w", err)
	}

	for i := range movements {
		m := &movements[i]
		if m.ID == nil || !m.IsPaid || m.IsCreditCardMovement() || !isInMonthOrAfter(m.Date, from) {
			continue
		}
		if excludeMovementID != nil && *m.ID == *excludeMovementID {
			continue
		}

		m.RecurrentID = &newRecurrentID
		if _, err := u.movementRepo.Update(ctx, tx, *m.ID, *m); err != nil {
			return fmt.Errorf("error moving paid movement to new chain: %w", err)
		}
	}

	return nil
}

func (u *Movement) findFollowingInChain(ctx context.Context, recurrentID, excludeMovementID uuid.UUID) (domain.MovementList, error) {
	movements, err := u.movementRepo.FindAllByRecurrentID(ctx, recurrentID)
	if err != nil {
		return nil, fmt.Errorf("error finding following credit card movements: %w", err)
	}

	following := make(domain.MovementList, 0, len(movements))
	for _, m := range movements {
		if m.ID != nil && *m.ID != excludeMovementID {
			following = append(following, m)
		}
	}

	return following, nil
}

func (u *Movement) updateFollowingCreditCardMovementsInChain(
	ctx context.Context,
	tx *gorm.DB,
	ledger *cardLedger,
	following domain.MovementList,
	newRecurrentID uuid.UUID,
	newAmount money.Cents,
) error {
	for i := range following {
		m := &following[i]
		if m.CreditCardInfo != nil && m.CreditCardInfo.InvoiceID != nil {
			locked, err := u.movementRepo.FindByIDForUpdate(ctx, tx, *m.ID)
			if err != nil {
				return fmt.Errorf("error finding following movement: %w", err)
			}
			*m = locked

			invoiceID := *m.CreditCardInfo.InvoiceID
			if err := ledger.lock(ctx, tx, u.invoiceRepo, invoiceID); err != nil {
				return fmt.Errorf("error finding invoice for movement %s: %w", m.ID, err)
			}
			if !ledger.locked[invoiceID].IsPaid {
				ledger.amounts[invoiceID] += newAmount - m.Amount
				ledger.limits[*m.CreditCardInfo.CreditCardID] += newAmount - m.Amount
			}
		}

		m.Amount = newAmount
		m.RecurrentID = &newRecurrentID
		if _, err := u.movementRepo.Update(ctx, tx, *m.ID, *m); err != nil {
			return fmt.Errorf("error updating following movement: %w", err)
		}
	}

	return nil
}

func (u *Movement) updateSingleMovement(
	ctx context.Context,
	tx *gorm.DB,
	id uuid.UUID,
	existingMovement *domain.Movement,
	newMovement domain.Movement,
	result *domain.Movement,
) error {
	if existingMovement.IsCreditCardMovement() {
		if err := u.ensureCreditCardPurchasesNotFrozen(ctx, existingMovement); err != nil {
			return err
		}
	} else if existingMovement.IsPaid {
		if err := u.handlePaid(ctx, tx, *existingMovement, newMovement); err != nil {
			return err
		}
	}

	updated, err := u.movementRepo.Update(ctx, tx, id, newMovement)
	if err != nil {
		return fmt.Errorf("error updating movement: %w", err)
	}
	*result = updated
	return nil
}

// ensureCreditCardPurchasesNotFrozen rejeita (409) a alteração quando a compra, ou qualquer
// parcela dela a partir da atual, pertence a uma fatura já paga.
func (u *Movement) ensureCreditCardPurchasesNotFrozen(ctx context.Context, existingMovement *domain.Movement) error {
	if existingMovement.IsPaid {
		return errFrozenPurchase()
	}

	purchases := []domain.Movement{*existingMovement}
	if existingMovement.IsInstallmentMovement() && existingMovement.CreditCardInfo.InstallmentGroupID != nil {
		installments, err := u.movementRepo.FindByInstallmentGroupFromNumber(
			ctx,
			*existingMovement.CreditCardInfo.InstallmentGroupID,
			*existingMovement.CreditCardInfo.InstallmentNumber,
		)
		if err != nil {
			return fmt.Errorf("error finding installments: %w", err)
		}
		purchases = installments
	}

	for _, purchase := range purchases {
		if purchase.CreditCardInfo == nil || purchase.CreditCardInfo.InvoiceID == nil {
			continue
		}

		invoice, err := u.invoiceRepo.FindByID(ctx, *purchase.CreditCardInfo.InvoiceID)
		if err != nil {
			return fmt.Errorf("error finding invoice: %w", err)
		}

		if invoice.IsPaid {
			return errFrozenPurchase()
		}
	}

	return nil
}

// updateAllNextCreditCard cobre compra avulsa (equivale a "só esta") e parcelada
// (reescreve a parcela atual e as seguintes, cada uma na sua fatura).
func (u *Movement) updateAllNextCreditCard(
	ctx context.Context,
	tx *gorm.DB,
	id uuid.UUID,
	existingMovement *domain.Movement,
	newMovement domain.Movement,
	result *domain.Movement,
) error {
	if err := u.ensureCreditCardPurchasesNotFrozen(ctx, existingMovement); err != nil {
		return err
	}

	installments := domain.MovementList{*existingMovement}
	if existingMovement.IsInstallmentMovement() {
		found, err := u.movementRepo.FindByInstallmentGroupFromNumber(
			ctx,
			*existingMovement.CreditCardInfo.InstallmentGroupID,
			*existingMovement.CreditCardInfo.InstallmentNumber,
		)
		if err != nil {
			return fmt.Errorf("error finding installments: %w", err)
		}
		installments = found
	}

	changes := make([]domain.Movement, len(installments))
	targets := make([]*domain.Invoice, len(installments))
	invoiceIDs := make([]uuid.UUID, 0, len(installments)+1)
	for i := range installments {
		changes[i] = newMovement
		if *installments[i].ID != id {
			changes[i] = propagateToNextInstallment(installments[i], newMovement)
		}

		target, err := u.resolveTargetInvoice(ctx, &installments[i], &changes[i])
		if err != nil {
			return err
		}
		targets[i] = target

		invoiceIDs = append(invoiceIDs, *installments[i].CreditCardInfo.InvoiceID)
		if target != nil {
			invoiceIDs = append(invoiceIDs, *target.ID)
		}
	}

	ledger := newCardLedger()
	if err := ledger.lock(ctx, tx, u.invoiceRepo, invoiceIDs...); err != nil {
		return err
	}

	for i := range installments {
		current, next := installments[i], changes[i]
		if err := u.handleCreditCardMovementUpdate(ctx, tx, ledger, &current, &next, targets[i]); err != nil {
			return err
		}

		updated, err := u.movementRepo.Update(ctx, tx, *current.ID, next)
		if err != nil {
			return fmt.Errorf("error updating movement: %w", err)
		}
		if *current.ID == id {
			*result = updated
		}
	}

	return ledger.apply(ctx, tx, u.invoiceRepo, u.creditCardRepo)
}

// propagateToNextInstallment aplica à parcela seguinte só os campos que valem para toda
// a série (a data e a carteira de cada parcela são preservadas).
func propagateToNextInstallment(current, changes domain.Movement) domain.Movement {
	next := current
	next.CreditCardInfo = nil
	if changes.Amount != 0 {
		next.Amount = changes.Amount
	}
	if changes.Description != "" {
		next.Description = changes.Description
	}
	if changes.CategoryID != nil {
		next.CategoryID = changes.CategoryID
		next.SubCategoryID = changes.SubCategoryID
	}
	return next
}
