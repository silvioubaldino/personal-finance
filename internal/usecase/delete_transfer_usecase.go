package usecase

import (
	"context"
	"fmt"

	"personal-finance/internal/infrastructure/repository/transaction"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type DeleteTransfer struct {
	movementRepo MovementRepository
	walletRepo   WalletRepository
	txManager    transaction.Manager
}

func NewDeleteTransfer(
	movementRepo MovementRepository,
	walletRepo WalletRepository,
	txManager transaction.Manager,
) DeleteTransfer {
	return DeleteTransfer{
		movementRepo: movementRepo,
		walletRepo:   walletRepo,
		txManager:    txManager,
	}
}

// Execute deletes both legs of an internal transfer pair atomically, reverting the wallet
// balances it moved if the transfer was paid. A transfer is never deleted one leg at a
// time: half a transfer is an invalid state (one wallet balance would stay moved while the
// other reverts).
func (u *DeleteTransfer) Execute(ctx context.Context, pairID uuid.UUID) error {
	return u.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		pairMovements, err := u.movementRepo.FindByPairIDForUpdate(ctx, tx, pairID)
		if err != nil {
			return fmt.Errorf("error finding pair movements: %w", err)
		}

		origin, destination, err := identifyTransferPair(pairMovements)
		if err != nil {
			return err
		}

		if err := u.movementRepo.Delete(ctx, tx, *origin.ID); err != nil {
			return fmt.Errorf("error deleting origin movement: %w", err)
		}

		if err := u.movementRepo.Delete(ctx, tx, *destination.ID); err != nil {
			return fmt.Errorf("error deleting destination movement: %w", err)
		}

		if !origin.IsPaid {
			return nil
		}

		balances := make(deltaSet)
		balances[*origin.WalletID] -= origin.Amount
		balances[*destination.WalletID] -= destination.Amount

		return balances.addBalances(ctx, tx, u.walletRepo)
	})
}
