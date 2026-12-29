package usecase

import (
	"personal-finance/internal/domain/money"
	"testing"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestStatementUseCase_ConfirmInvoice_CategoryFallback(t *testing.T) {
	var (
		creditCardID  = uuid.New()
		walletID      = uuid.New()
		invoiceID     = uuid.New()
		incomeID      = uuid.New()
		uncategorized = uuid.MustParse(domain.UncategorizedCategoryID)
	)

	targetInvoice := domain.Invoice{
		ID: &invoiceID, CreditCardID: &creditCardID,
		PeriodStart: mustParseDate("2026-05-01"), PeriodEnd: mustParseDate("2030-01-01"),
	}
	card := domain.CreditCard{ID: &creditCardID, ClosingDay: 3, DueDay: 10, CreditLimit: 1000000, DefaultWalletID: &walletID}
	single := func(amount money.Cents, categoryID *uuid.UUID) domain.ExtractedMovement {
		return domain.ExtractedMovement{Date: "2026-05-12", Description: "LOJA", Amount: amount, CategoryID: categoryID}
	}

	type (
		input struct {
			movement domain.ExtractedMovement
		}
		expected struct {
			categories []uuid.UUID
			err        error
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should use the expense fallback when a purchase has no category": {
			input:    input{movement: single(-5000, nil)},
			expected: expected{categories: []uuid.UUID{uncategorized}},
		},
		"should use the expense fallback when a refund has no category": {
			input:    input{movement: single(5000, nil)},
			expected: expected{categories: []uuid.UUID{uncategorized}},
		},
		"should use the expense fallback on every installment when a purchase has no category": {
			input:    input{movement: installmentItem("2026-05-12", "TV 01/03", -10000, 1, 3)},
			expected: expected{categories: []uuid.UUID{uncategorized, uncategorized, uncategorized}},
		},
		"should use the expense fallback on every installment when a refund has no category": {
			input:    input{movement: installmentItem("2026-05-12", "TV 01/03", 10000, 1, 3)},
			expected: expected{categories: []uuid.UUID{uncategorized, uncategorized, uncategorized}},
		},
		"should keep the category when an income one is sent": {
			input:    input{movement: single(5000, &incomeID)},
			expected: expected{categories: []uuid.UUID{incomeID}},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				store = &fakeImportStore{card: card, invoices: []domain.Invoice{targetInvoice}}
				uc    = newConfirmUseCase(store, nil, nil)
				input = domain.InvoiceConfirmInput{
					CreditCardID: creditCardID, InvoiceID: &invoiceID,
					Movements: []domain.ExtractedMovement{tc.input.movement},
				}
			)

			// Act
			_, err := uc.ConfirmInvoice(authedCtx(), input)

			// Assert
			categories := make([]uuid.UUID, 0, len(store.movements))
			for _, movement := range store.movements {
				categories = append(categories, *movement.CategoryID)
			}
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.categories, categories)
		})
	}
}
