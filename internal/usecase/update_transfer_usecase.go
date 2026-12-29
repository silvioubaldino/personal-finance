package usecase

import (
	"context"
	"fmt"
	"personal-finance/internal/domain/money"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/repository/transaction"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type UpdateTransferInput struct {
	PairID              uuid.UUID   `json:"pair_id"`
	OriginWalletID      uuid.UUID   `json:"origin_wallet_id"`
	DestinationWalletID uuid.UUID   `json:"destination_wallet_id"`
	Amount              money.Cents `json:"amount_cents"`
	Date                time.Time   `json:"date"`
	Description         string      `json:"description"`
}

type UpdateTransfer struct {
	movementRepo MovementRepository
	walletRepo   WalletRepository
	txManager    transaction.Manager
}

func NewUpdateTransfer(
	movementRepo MovementRepository,
	walletRepo WalletRepository,
	txManager transaction.Manager,
) UpdateTransfer {
	return UpdateTransfer{
		movementRepo: movementRepo,
		walletRepo:   walletRepo,
		txManager:    txManager,
	}
}

// Execute updates both legs of an internal transfer pair atomically. A transfer is never
// updated one leg at a time: half a transfer is an invalid state (one wallet balance would
// move without the other).
func (u *UpdateTransfer) Execute(ctx context.Context, input UpdateTransferInput) (TransferOutput, error) {
	if err := u.validateInput(input); err != nil {
		return TransferOutput{}, err
	}

	originWallet, err := u.walletRepo.FindByID(ctx, &input.OriginWalletID)
	if err != nil {
		return TransferOutput{}, fmt.Errorf("error finding origin wallet: %w", err)
	}

	destinationWallet, err := u.walletRepo.FindByID(ctx, &input.DestinationWalletID)
	if err != nil {
		return TransferOutput{}, fmt.Errorf("error finding destination wallet: %w", err)
	}

	outCategoryID := uuid.MustParse(domain.InternalTransferOutCategoryID)
	inCategoryID := uuid.MustParse(domain.InternalTransferInCategoryID)
	newDescription := u.buildDescription(input.Description, originWallet.Description, destinationWallet.Description)

	var result TransferOutput

	err = u.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		pairMovements, err := u.movementRepo.FindByPairIDForUpdate(ctx, tx, input.PairID)
		if err != nil {
			return fmt.Errorf("error finding pair movements: %w", err)
		}

		oldOrigin, oldDestination, err := identifyTransferPair(pairMovements)
		if err != nil {
			return err
		}

		newOrigin := oldOrigin
		newOrigin.Description = newDescription
		newOrigin.Amount = -input.Amount
		newOrigin.Date = &input.Date
		newOrigin.WalletID = &input.OriginWalletID
		newOrigin.CategoryID = &outCategoryID

		newDestination := oldDestination
		newDestination.Description = newDescription
		newDestination.Amount = input.Amount
		newDestination.Date = &input.Date
		newDestination.WalletID = &input.DestinationWalletID
		newDestination.CategoryID = &inCategoryID

		balances := make(deltaSet)
		if oldOrigin.IsPaid {
			// Reverting the old legs and applying the new ones are accumulated together, so a
			// wallet touched by both — the usual case, where only the amount changed — ends up
			// with a single net write.
			balances[*oldOrigin.WalletID] -= oldOrigin.Amount
			balances[*oldDestination.WalletID] -= oldDestination.Amount
			balances[input.OriginWalletID] -= input.Amount
			balances[input.DestinationWalletID] += input.Amount

			if originWallet.Balance+balances[input.OriginWalletID] < 0 {
				return ErrInsufficientBalance
			}
		}

		updatedOrigin, err := u.movementRepo.Update(ctx, tx, *oldOrigin.ID, newOrigin)
		if err != nil {
			return fmt.Errorf("error updating origin movement: %w", err)
		}

		updatedDestination, err := u.movementRepo.Update(ctx, tx, *oldDestination.ID, newDestination)
		if err != nil {
			return fmt.Errorf("error updating destination movement: %w", err)
		}

		if err := balances.addBalances(ctx, tx, u.walletRepo); err != nil {
			return err
		}

		result = TransferOutput{
			PairID:              input.PairID,
			OriginMovement:      updatedOrigin,
			DestinationMovement: updatedDestination,
		}

		return nil
	})
	if err != nil {
		return TransferOutput{}, err
	}

	return result, nil
}

func (u *UpdateTransfer) validateInput(input UpdateTransferInput) error {
	if input.OriginWalletID == input.DestinationWalletID {
		return ErrSameWalletTransfer
	}

	if input.Amount <= 0 {
		return ErrInvalidTransferAmount
	}

	if input.Date.IsZero() {
		return ErrDateRequired
	}

	return nil
}

func (u *UpdateTransfer) buildDescription(description, originWallet, destinationWallet string) string {
	if description != "" {
		return fmt.Sprintf("Transferência de %s para %s - %s", originWallet, destinationWallet, description)
	}
	return fmt.Sprintf("Transferência de %s para %s", originWallet, destinationWallet)
}
