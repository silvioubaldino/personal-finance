package domain_test

import (
	"encoding/json"
	"personal-finance/internal/domain/money"
	"testing"

	"personal-finance/internal/domain"

	"github.com/stretchr/testify/assert"
)

func TestApplyPrintedSign(t *testing.T) {
	type (
		input struct {
			amount       money.Cents
			amountText   string
			documentType domain.DocumentType
		}
		expected struct {
			output   money.Cents
			negative bool
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should turn a plus line into credit on invoices": {
			input:    input{amount: -3590, amountText: "+ R$ 35,90", documentType: domain.DocInvoice},
			expected: expected{output: 3590},
		},
		"should turn a plus line into income on statements": {
			input:    input{amount: -5000, amountText: "+ R$ 50,00", documentType: domain.DocStatement},
			expected: expected{output: 5000},
		},
		"should apply a plus on unknown documents": {
			input:    input{amount: -5000, amountText: "+50,00", documentType: domain.DocUnknown},
			expected: expected{output: 5000},
		},
		"should apply the plus next to the value when a dash precedes it": {
			input:    input{amount: -3590, amountText: "- + R$ 35,90", documentType: domain.DocStatement},
			expected: expected{output: 3590},
		},
		"should apply a plus between the currency and the value": {
			input:    input{amount: -3590, amountText: "R$ + 35,90", documentType: domain.DocInvoice},
			expected: expected{output: 3590},
		},
		"should apply a trailing plus": {
			input:    input{amount: -3590, amountText: "35,90+", documentType: domain.DocInvoice},
			expected: expected{output: 3590},
		},
		"should keep the leading plus when a dash follows the value": {
			input:    input{amount: -3590, amountText: "+ R$ 35,90 -", documentType: domain.DocInvoice},
			expected: expected{output: 3590},
		},
		"should apply a plus separated by non breaking spaces": {
			input:    input{amount: -3590, amountText: "+\u00a0R$\u00a035,90", documentType: domain.DocInvoice},
			expected: expected{output: 3590},
		},
		"should apply a plus before a dollar value with marker": {
			input:    input{amount: -1000, amountText: "+ US$ 10.00 C", documentType: domain.DocInvoice},
			expected: expected{output: 1000},
		},
		"should turn a minus line into expense on statements": {
			input:    input{amount: 2000, amountText: "- R$ 20,00", documentType: domain.DocStatement},
			expected: expected{output: -2000, negative: true},
		},
		"should apply a minus between the currency and the value": {
			input:    input{amount: 2000, amountText: "R$ -20,00", documentType: domain.DocStatement},
			expected: expected{output: -2000, negative: true},
		},
		"should apply a unicode minus": {
			input:    input{amount: 2000, amountText: "−20,00", documentType: domain.DocStatement},
			expected: expected{output: -2000, negative: true},
		},
		"should apply an en dash": {
			input:    input{amount: 2000, amountText: "– R$ 20,00", documentType: domain.DocStatement},
			expected: expected{output: -2000, negative: true},
		},
		"should apply a trailing minus": {
			input:    input{amount: 2000, amountText: "20,00 -", documentType: domain.DocStatement},
			expected: expected{output: -2000, negative: true},
		},
		"should ignore a minus on invoices": {
			input:    input{amount: 2000, amountText: "- R$ 20,00", documentType: domain.DocInvoice},
			expected: expected{output: 2000},
		},
		"should ignore a minus on unknown documents": {
			input:    input{amount: 2000, amountText: "- R$ 20,00", documentType: domain.DocUnknown},
			expected: expected{output: 2000},
		},
		"should keep the amount without a sign": {
			input:    input{amount: -8000, amountText: "R$ 80,00", documentType: domain.DocStatement},
			expected: expected{output: -8000, negative: true},
		},
		"should keep the amount with a credit marker only": {
			input:    input{amount: -8000, amountText: "80,00 C", documentType: domain.DocStatement},
			expected: expected{output: -8000, negative: true},
		},
		"should keep the amount when the text is empty": {
			input:    input{amount: -8000, amountText: "", documentType: domain.DocStatement},
			expected: expected{output: -8000, negative: true},
		},
		"should keep the amount when the text is garbage": {
			input:    input{amount: -8000, amountText: "+ abc", documentType: domain.DocStatement},
			expected: expected{output: -8000, negative: true},
		},
		"should not read a sign from a date before the value": {
			input:    input{amount: 8000, amountText: "12-05 R$ 80,00", documentType: domain.DocStatement},
			expected: expected{output: 8000},
		},
		"should not create a negative zero": {
			input:    input{amount: 0, amountText: "- R$ 0,00", documentType: domain.DocStatement},
			expected: expected{output: 0},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Act
			output := domain.ApplyPrintedSign(tc.input.amount, tc.input.amountText, tc.input.documentType)

			// Assert
			assert.Equal(t, tc.expected.output, output)
			assert.Equal(t, tc.expected.negative, output < 0)
		})
	}
}

func TestPossibleSignErrorIndex(t *testing.T) {
	type (
		input struct {
			movements []domain.ExtractedMovement
			sum       money.Cents
			declared  money.Cents
		}
		expected struct {
			index int
			found bool
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should point to the first line when a purchase was read as credit": {
			input: input{
				movements: []domain.ExtractedMovement{{Amount: 3590}, {Amount: -10000}},
				sum:       -6410,
				declared:  -13590,
			},
			expected: expected{index: 0, found: true},
		},
		"should point to the line when a credit was read as a purchase": {
			input: input{
				movements: []domain.ExtractedMovement{{Amount: -10000}, {Amount: -3590}},
				sum:       -13590,
				declared:  -6410,
			},
			expected: expected{index: 1, found: true},
		},
		"should treat a positive declared total as a debt": {
			input: input{
				movements: []domain.ExtractedMovement{{Amount: -10000}, {Amount: -3590}},
				sum:       -13590,
				declared:  6410,
			},
			expected: expected{index: 1, found: true},
		},
		"should not point to any line when two are identical candidates": {
			input: input{
				movements: []domain.ExtractedMovement{{Amount: -3590}, {Amount: -3590}},
				sum:       -7180,
				declared:  0,
			},
			expected: expected{},
		},
		"should not consider an excluded line": {
			input: input{
				movements: []domain.ExtractedMovement{{Amount: -10000}, {Amount: -3590, Excluded: true}},
				sum:       -13590,
				declared:  -6410,
			},
			expected: expected{},
		},
		"should not point to a line when the difference is not exactly double": {
			input: input{
				movements: []domain.ExtractedMovement{{Amount: -10000}, {Amount: -3590}},
				sum:       -13590,
				declared:  -6411,
			},
			expected: expected{},
		},
		"should not consider a zero amount line": {
			input: input{
				movements: []domain.ExtractedMovement{{Amount: 0}},
				sum:       -1000,
				declared:  -1000,
			},
			expected: expected{},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Act
			index, found := domain.PossibleSignErrorIndex(tc.input.movements, tc.input.sum, tc.input.declared)

			// Assert
			assert.Equal(t, tc.expected.index, index)
			assert.Equal(t, tc.expected.found, found)
		})
	}
}

func TestExtractWarning_MarshalJSON(t *testing.T) {
	type (
		input struct {
			warning domain.ExtractWarning
		}
		expected struct {
			output string
			err    error
		}
	)

	first := 0

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should serialize movement_index zero": {
			input: input{warning: domain.ExtractWarning{Type: domain.WarningPossibleSignError, MovementIndex: &first}},
			expected: expected{
				output: `{"type":"possible_sign_error","movement_index":0}`,
			},
		},
		"should omit movement_index on other warnings": {
			input:    input{warning: domain.ExtractWarning{Type: domain.WarningLowConfidence}},
			expected: expected{output: `{"type":"low_confidence"}`},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Act
			output, err := json.Marshal(tc.input.warning)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.output, string(output))
		})
	}
}
