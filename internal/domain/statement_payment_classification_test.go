package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func d(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func TestClassifyInvoicePaymentLines(t *testing.T) {
	type (
		input struct {
			amounts      []float64
			previousPaid *float64
		}
		expected struct {
			reasons []string
		}
	)

	paid := func(v float64) *float64 { return &v }

	tests := map[string]struct {
		input    input
		expected expected
	}{
		"should classify the line matching the previous invoice paid amount as invoice_payment": {
			input:    input{amounts: []float64{6021.07}, previousPaid: paid(6021.07)},
			expected: expected{reasons: []string{ExclusionReasonInvoicePayment}},
		},
		"should classify a line with a different amount as advance_payment": {
			input:    input{amounts: []float64{150.00}, previousPaid: paid(6021.07)},
			expected: expected{reasons: []string{ExclusionReasonAdvancePayment}},
		},
		"should split the previous invoice payment from the advances of this invoice": {
			input: input{amounts: []float64{150.00, 178.44, 49.00}, previousPaid: paid(178.44)},
			expected: expected{reasons: []string{
				ExclusionReasonAdvancePayment, ExclusionReasonInvoicePayment, ExclusionReasonAdvancePayment,
			}},
		},
		"should match only the first line when two lines carry the previous invoice paid amount": {
			input: input{amounts: []float64{178.44, 178.44}, previousPaid: paid(178.44)},
			expected: expected{reasons: []string{
				ExclusionReasonInvoicePayment, ExclusionReasonAdvancePayment,
			}},
		},
		"should match within the invoice total tolerance": {
			input:    input{amounts: []float64{178.45}, previousPaid: paid(178.44)},
			expected: expected{reasons: []string{ExclusionReasonInvoicePayment}},
		},
		"should classify every line as invoice_payment when there is no reference": {
			input: input{amounts: []float64{178.44, 150.00}, previousPaid: nil},
			expected: expected{reasons: []string{
				ExclusionReasonInvoicePayment, ExclusionReasonInvoicePayment,
			}},
		},
		"should return no reasons when there are no payment lines": {
			input:    input{amounts: []float64{}, previousPaid: paid(178.44)},
			expected: expected{reasons: []string{}},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Act
			reasons := ClassifyInvoicePaymentLines(tc.input.amounts, tc.input.previousPaid)

			// Assert
			assert.Equal(t, tc.expected.reasons, reasons)
		})
	}
}
