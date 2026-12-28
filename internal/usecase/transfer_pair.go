package usecase

import "personal-finance/internal/domain"

// identifyTransferPair splits a pair into its origin (negative) and destination (positive)
// legs, rejecting anything that is not a well-formed internal transfer pair.
func identifyTransferPair(movements domain.MovementList) (origin, destination domain.Movement, err error) {
	if len(movements) != 2 {
		return domain.Movement{}, domain.Movement{}, ErrTransferPairNotFound
	}

	for _, m := range movements {
		if m.TypePayment != domain.TypePaymentInternalTransfer {
			return domain.Movement{}, domain.Movement{}, ErrMovementNotInternalTransfer
		}

		if m.Amount < 0 {
			origin = m
		} else {
			destination = m
		}
	}

	if origin.ID == nil || destination.ID == nil {
		return domain.Movement{}, domain.Movement{}, ErrTransferPairNotFound
	}

	return origin, destination, nil
}
