package usecase

import (
	"personal-finance/internal/domain/money"
	"strconv"
	"testing"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestStatementUseCase_ConfirmInvoice_CreditLimitWarning(t *testing.T) {
	var (
		creditCardID = uuid.New()
		walletID     = uuid.New()
		invoiceID    = uuid.New()
		groupID      = uuid.New()
		registeredID = uuid.New()
		registeredAt = mustParseDate("2026-05-12")
		userID       = "user-123"
	)

	targetInvoice := domain.Invoice{
		ID: &invoiceID, CreditCardID: &creditCardID, Amount: -50000,
		PeriodStart: mustParseDate("2026-05-01"), PeriodEnd: mustParseDate("2030-01-01"),
	}
	card := func(limit money.Cents) domain.CreditCard {
		return domain.CreditCard{
			ID: &creditCardID, ClosingDay: 3, DueDay: 10, CreditLimit: limit, DefaultWalletID: &walletID,
		}
	}
	registered := domain.Movement{
		ID: &registeredID, Amount: -10000, Date: &registeredAt,
		CreditCardInfo: &domain.CreditCardMovement{
			InvoiceID: &invoiceID, CreditCardID: &creditCardID, InstallmentGroupID: &groupID,
			InstallmentNumber: intPtr(1), TotalInstallments: intPtr(3),
		},
	}
	linked := func(amount money.Cents) domain.ExtractedMovement {
		item := installmentItem("2026-05-12", "TV 01/03", amount, 1, 3)
		item.InstallmentGroupID = &groupID
		return item
	}
	item := func(amount money.Cents) domain.ExtractedMovement {
		return domain.ExtractedMovement{Date: "2026-05-12", Description: "MERCADO", Amount: amount}
	}
	warning := func(detected string) []domain.ExtractWarning {
		value, err := strconv.ParseFloat(detected, 64)
		if err != nil {
			panic(err)
		}
		cents := money.FromFloat(value)
		return []domain.ExtractWarning{{Type: domain.WarningCreditLimitExceeded, Detected: detected, DetectedCents: &cents}}
	}
	alreadyImported := map[string]bool{
		domain.ComputeIdempotencyHash(userID, creditCardID.String(), registeredAt, -45020, "MERCADO"): true,
	}

	type (
		input struct {
			movements  []domain.ExtractedMovement
			limit      money.Cents
			concurrent money.Cents
			series     domain.MovementList
			existing   map[string]bool
		}
		expected struct {
			warnings []domain.ExtractWarning
			err      error
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should warn when a single item exceeds the limit": {
			input:    input{movements: []domain.ExtractedMovement{item(-45020)}, limit: 10000},
			expected: expected{warnings: warning("-350.20")},
		},
		"should warn when an installment series exceeds the limit": {
			input: input{
				movements: []domain.ExtractedMovement{installmentItem("2026-05-12", "TV 01/12", -5000, 1, 12)},
				limit:     10000,
			},
			expected: expected{warnings: warning("-500.00")},
		},
		"should warn when a link raises the amount above the limit": {
			input: input{
				movements: []domain.ExtractedMovement{linked(-16000)},
				limit:     5000,
				series:    domain.MovementList{registered},
			},
			expected: expected{warnings: warning("-10.00")},
		},
		"should not warn when a link keeps the amount of a card already negative": {
			input: input{
				movements: []domain.ExtractedMovement{linked(-10000)},
				limit:     -5000,
				series:    domain.MovementList{registered},
			},
			expected: expected{},
		},
		"should report the limit returned by the database": {
			input:    input{movements: []domain.ExtractedMovement{item(-15000)}, limit: 10000, concurrent: -2000},
			expected: expected{warnings: warning("-70.00")},
		},
		"should not warn when the limit ends at zero": {
			input:    input{movements: []domain.ExtractedMovement{item(-10000)}, limit: 10000},
			expected: expected{},
		},
		"should not warn when a credit leaves the limit still negative": {
			input:    input{movements: []domain.ExtractedMovement{item(10000)}, limit: -50000},
			expected: expected{},
		},
		"should not warn when the import consumes no limit on balance": {
			input: input{
				movements: []domain.ExtractedMovement{
					item(-10000),
					{Date: "2026-05-13", Description: "ESTORNO", Amount: 10000},
				},
				limit: -50000,
			},
			expected: expected{},
		},
		"should not warn when the invoice was already imported": {
			input:    input{movements: []domain.ExtractedMovement{item(-45020)}, limit: -35020, existing: alreadyImported},
			expected: expected{},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				store = &fakeImportStore{
					card:                 card(tc.input.limit),
					concurrentLimitDelta: tc.input.concurrent,
					installments:         tc.input.series,
					existing:             tc.input.existing,
					invoices:             []domain.Invoice{targetInvoice},
				}
				uc = newConfirmUseCase(store, nil, nil)
			)

			// Act
			result, err := uc.ConfirmInvoice(authedCtx(), domain.InvoiceConfirmInput{
				CreditCardID: creditCardID, Movements: tc.input.movements,
			})

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.warnings, result.Warnings)
		})
	}
}
