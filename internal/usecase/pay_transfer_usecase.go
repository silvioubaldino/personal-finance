package usecase

import (
	"context"
	"fmt"
	"personal-finance/internal/domain/money"

	"personal-finance/internal/infrastructure/repository/transaction"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type PayTransfer struct {
	movementRepo MovementRepository
	walletRepo   WalletRepository
	txManager    transaction.Manager
}

func NewPayTransfer(
	movementRepo MovementRepository,
	walletRepo WalletRepository,
	txManager transaction.Manager,
) PayTransfer {
	return PayTransfer{
		movementRepo: movementRepo,
		walletRepo:   walletRepo,
		txManager:    txManager,
	}
}

// Execute settles both legs of an internal transfer pair atomically, moving both wallet
// balances. A transfer is never settled one leg at a time: half a transfer is an invalid
// state (one balance moves while the other stays put).
func (u *PayTransfer) Execute(ctx context.Context, pairID uuid.UUID) (TransferOutput, error) {
	return u.settle(ctx, pairID, true, ErrMovementAlreadyPaid)
}

// Revert unsettles both legs of an internal transfer pair atomically, undoing the balance
// movement of both wallets.
func (u *PayTransfer) Revert(ctx context.Context, pairID uuid.UUID) (TransferOutput, error) {
	return u.settle(ctx, pairID, false, ErrMovementNotPaid)
}

func (u *PayTransfer) settle(
	ctx context.Context,
	pairID uuid.UUID,
	isPaid bool,
	alreadyInStateErr error,
) (TransferOutput, error) {
	var result TransferOutput

	err := u.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		pairMovements, err := u.movementRepo.FindByPairIDForUpdate(ctx, tx, pairID)
		if err != nil {
			return fmt.Errorf("error finding pair movements: %w", err)
		}

		origin, destination, err := identifyTransferPair(pairMovements)
		if err != nil {
			return err
		}

		// A pair whose legs disagree on is_paid has one wallet already moved and the other not,
		// so there is no balance delta that settles it correctly. Reject it instead of guessing.
		if origin.IsPaid != destination.IsPaid {
			return ErrTransferPairInconsistentPayment
		}

		if origin.IsPaid == isPaid {
			return alreadyInStateErr
		}

		// Paying applies the movements to the balances; reverting undoes them. The wallet being
		// debited is the origin when paying and the destination when reverting — that is the one
		// that can end up negative.
		sign := money.Cents(1)
		debitedWalletID := origin.WalletID
		if !isPaid {
			sign = -1
			debitedWalletID = destination.WalletID
		}

		balances := make(deltaSet)
		balances[*origin.WalletID] += sign * origin.Amount
		balances[*destination.WalletID] += sign * destination.Amount

		debited, err := u.walletRepo.FindByID(ctx, debitedWalletID)
		if err != nil {
			return fmt.Errorf("error finding wallet: %w", err)
		}

		if debited.Balance+balances[*debitedWalletID] < 0 {
			return ErrInsufficientBalance
		}

		origin.IsPaid = isPaid
		destination.IsPaid = isPaid

		updatedOrigin, err := u.movementRepo.UpdateIsPaid(ctx, tx, *origin.ID, origin)
		if err != nil {
			return fmt.Errorf("error updating origin movement: %w", err)
		}

		updatedDestination, err := u.movementRepo.UpdateIsPaid(ctx, tx, *destination.ID, destination)
		if err != nil {
			return fmt.Errorf("error updating destination movement: %w", err)
		}

		if err := balances.addBalances(ctx, tx, u.walletRepo); err != nil {
			return err
		}

		result = TransferOutput{
			PairID:              pairID,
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
