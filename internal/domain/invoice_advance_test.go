package domain

import (
	"personal-finance/internal/domain/money"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestInvoice_WithAdvancePayments(t *testing.T) {
	id1, id2 := uuid.New(), uuid.New()
	date := time.Date(2026, 1, 11, 0, 0, 0, 0, time.UTC)

	tests := map[string]struct {
		amount            money.Cents
		payments          []InvoiceAdvancePayment
		expectedAdvance   money.Cents
		expectedRemaining money.Cents
	}{
		"no advance keeps remaining equal to amount": {
			amount:            -150390,
			expectedAdvance:   0,
			expectedRemaining: -150390,
		},
		"sums advances and subtracts from amount (Mercado Pago case)": {
			amount: -150390,
			payments: []InvoiceAdvancePayment{
				{ID: id1, PaymentDate: date, Amount: -15000},
				{ID: id2, PaymentDate: date.AddDate(0, 0, 5), Amount: -4900},
			},
			expectedAdvance:   -19900,
			expectedRemaining: -130490,
		},
		"rounds floating point noise to cents": {
			amount: -30,
			payments: []InvoiceAdvancePayment{
				{ID: id1, Amount: -10},
				{ID: id2, Amount: -10},
			},
			expectedAdvance:   -20,
			expectedRemaining: -10,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			invoice := Invoice{Amount: tc.amount}

			result := invoice.WithAdvancePayments(tc.payments)

			assert.Equal(t, tc.amount, result.Amount)
			assert.Equal(t, tc.expectedAdvance, result.AdvancePaidAmount)
			assert.Equal(t, tc.expectedRemaining, result.RemainingAmount)
			assert.Equal(t, tc.payments, result.AdvancePayments)
		})
	}
}

func TestNewInvoiceAdvancePayments(t *testing.T) {
	id := uuid.New()
	walletID := uuid.New()
	date := time.Date(2026, 1, 11, 0, 0, 0, 0, time.UTC)

	movements := MovementList{
		{ID: &id, Amount: -15000, Date: &date, WalletID: &walletID, Description: "Adiantamento", TypePayment: TypePaymentInvoiceAdvancePayment},
		{ID: &id, Amount: -1000, TypePayment: TypePaymentInvoicePayment},
		{Amount: -500, TypePayment: TypePaymentInvoiceAdvancePayment},
	}

	result := NewInvoiceAdvancePayments(movements)

	assert.Equal(t, []InvoiceAdvancePayment{
		{ID: id, PaymentDate: date, Amount: -15000, WalletID: &walletID, Description: "Adiantamento"},
	}, result)
}
