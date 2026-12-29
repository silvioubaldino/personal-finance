package domain

import (
	"personal-finance/internal/domain/money"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestWallet_HasSufficientBalance(t *testing.T) {
	id := uuid.New()
	tests := map[string]struct {
		wallet  Wallet
		amount  money.Cents
		expects bool
	}{
		"sufficient balance for debit": {
			wallet:  Wallet{ID: &id, Balance: 10000},
			amount:  -5000,
			expects: true,
		},
		"insufficient balance for debit": {
			wallet:  Wallet{ID: &id, Balance: 3000},
			amount:  -5000,
			expects: false,
		},
		"exact balance for debit": {
			wallet:  Wallet{ID: &id, Balance: 5000},
			amount:  -5000,
			expects: true,
		},
		"credit does not require balance": {
			wallet:  Wallet{ID: &id, Balance: 0.0},
			amount:  10000,
			expects: true,
		},
		"zero debit": {
			wallet:  Wallet{ID: &id, Balance: 1000},
			amount:  0.0,
			expects: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result := tc.wallet.HasSufficientBalance(tc.amount)
			assert.Equal(t, tc.expects, result)
		})
	}
}
