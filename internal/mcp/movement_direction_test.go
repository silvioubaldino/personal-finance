package mcp

import (
	"testing"

	"personal-finance/internal/domain"
	"personal-finance/internal/domain/money"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func directionMovement(typePayment domain.TypePayment, amount float64, categoryID *uuid.UUID, categoryIsIncome bool) domain.Movement {
	return domain.Movement{
		TypePayment: typePayment,
		Amount:      money.FromFloat(amount),
		CategoryID:  categoryID,
		Category:    domain.Category{ID: categoryID, IsIncome: categoryIsIncome},
	}
}

func TestMovementOutDirection(t *testing.T) {
	type (
		input struct {
			movement domain.Movement
		}
		expected struct {
			isIncome bool
			amount   float64
			kind     string
		}
	)
	category := uuid.New()

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should be income when a card refund is in an expense category": {
			input:    input{movement: directionMovement(domain.TypePaymentCreditCard, 40, &category, false)},
			expected: expected{isIncome: true, amount: 40, kind: "crédito no cartão"},
		},
		"should be expense when a card purchase is in an expense category": {
			input:    input{movement: directionMovement(domain.TypePaymentCreditCard, -40, &category, false)},
			expected: expected{isIncome: false, amount: 40, kind: "despesa"},
		},
		"should be expense when a card purchase is in an income category": {
			input:    input{movement: directionMovement(domain.TypePaymentCreditCard, -40, &category, true)},
			expected: expected{isIncome: false, amount: 40, kind: "despesa"},
		},
		"should follow the category when a wallet movement is positive in an expense category": {
			input:    input{movement: directionMovement(domain.TypePaymentDebit, 40, &category, false)},
			expected: expected{isIncome: false, amount: 40, kind: "despesa"},
		},
		"should follow the category when a wallet movement is in an income category": {
			input:    input{movement: directionMovement(domain.TypePaymentDebit, 40, &category, true)},
			expected: expected{isIncome: true, amount: 40, kind: "receita"},
		},
		"should follow the sign when a wallet movement has no category": {
			input:    input{movement: directionMovement(domain.TypePaymentDebit, 40, nil, false)},
			expected: expected{isIncome: true, amount: 40, kind: "receita"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Act
			out := Deps{}.movementOut(tc.input.movement)
			kind := updateKind(tc.input.movement)

			// Assert
			assert.Equal(t, tc.expected, expected{isIncome: out.IsIncome, amount: out.Amount, kind: kind})
		})
	}
}

func TestRecategorizedIsIncome(t *testing.T) {
	type (
		input struct {
			movement domain.Movement
			category domain.Category
		}
		expected struct {
			isIncome bool
			err      error
		}
	)
	var (
		current = uuid.New()
		other   = uuid.New()
		refused = invalidInput("no cartão, category_id deve ser de despesa, também em estorno")
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should keep the credit when a card refund moves to another expense category": {
			input:    input{directionMovement(domain.TypePaymentCreditCard, 40, &current, false), domain.Category{ID: &other}},
			expected: expected{isIncome: true},
		},
		"should keep the credit when a card refund leaves an income category": {
			input:    input{directionMovement(domain.TypePaymentCreditCard, 40, &current, true), domain.Category{ID: &other}},
			expected: expected{isIncome: true},
		},
		"should keep the debit when a card purchase moves to another expense category": {
			input:    input{directionMovement(domain.TypePaymentCreditCard, -40, &current, false), domain.Category{ID: &other}},
			expected: expected{isIncome: false},
		},
		"should keep the credit when the income category sent is the current one": {
			input:    input{directionMovement(domain.TypePaymentCreditCard, 40, &current, true), domain.Category{ID: &current, IsIncome: true}},
			expected: expected{isIncome: true},
		},
		"should refuse when a card purchase moves to an income category": {
			input:    input{directionMovement(domain.TypePaymentCreditCard, -40, &current, false), domain.Category{ID: &other, IsIncome: true}},
			expected: expected{err: refused},
		},
		"should refuse when a card refund moves to an income category": {
			input:    input{directionMovement(domain.TypePaymentCreditCard, 40, &current, false), domain.Category{ID: &other, IsIncome: true}},
			expected: expected{err: refused},
		},
		"should follow the new category when a wallet movement changes category": {
			input:    input{directionMovement(domain.TypePaymentDebit, -40, &current, false), domain.Category{ID: &other, IsIncome: true}},
			expected: expected{isIncome: true},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Act
			isIncome, err := recategorizedIsIncome(tc.input.movement, tc.input.category)

			// Assert
			assert.Equal(t, tc.expected, expected{isIncome: isIncome, err: err})
		})
	}
}
