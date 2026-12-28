package repository

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestImportRepository_FindCardInvoicesWallet(t *testing.T) {
	var (
		userID    = "user-test-id"
		storedID  = uuid.New()
		defaultID = uuid.New()
		cardID    = uuid.New()
		day       = time.Date(2026, time.January, 10, 0, 0, 0, 0, time.UTC)
	)

	type (
		input struct {
			isPaid bool
		}
		expected struct {
			walletID uuid.UUID
			err      error
		}
	)

	tests := map[string]struct {
		input    input
		expected expected
	}{
		"should return the card default wallet when invoice is open": {
			input:    input{isPaid: false},
			expected: expected{walletID: defaultID},
		},
		"should return the paying wallet when invoice is paid": {
			input:    input{isPaid: true},
			expected: expected{walletID: storedID},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				db        = setupInvoiceTestDB()
				repo      = NewImportRepository()
				invoiceID = uuid.New()
			)
			db.Create(&WalletDB{ID: &storedID, UserID: userID})
			db.Create(&WalletDB{ID: &defaultID, UserID: userID})
			db.Omit("DefaultWallet").Create(&CreditCardDB{ID: &cardID, DefaultWalletID: &defaultID, UserID: userID})
			db.Omit("CreditCard", "Wallet").Create(&InvoiceDB{
				ID: &invoiceID, CreditCardID: &cardID, WalletID: &storedID, IsPaid: tc.input.isPaid,
				PeriodStart: day, PeriodEnd: day, UserID: userID,
			})

			// Act
			result, err := repo.FindCardInvoices(createInvoiceTestContext(), db, cardID, day, day, nil)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.walletID, *result[0].WalletID)
		})
	}
}
