package domain

import (
	"personal-finance/internal/domain/money"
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
			amounts      []money.Cents
			previousPaid *money.Cents
		}
		expected struct {
			reasons []string
		}
	)

	paid := func(v money.Cents) *money.Cents { return &v }

	tests := map[string]struct {
		input    input
		expected expected
	}{
		"should classify the line matching the previous invoice paid amount as invoice_payment": {
			input:    input{amounts: []money.Cents{602107}, previousPaid: paid(602107)},
			expected: expected{reasons: []string{ExclusionReasonInvoicePayment}},
		},
		"should classify a line with a different amount as advance_payment": {
			input:    input{amounts: []money.Cents{15000}, previousPaid: paid(602107)},
			expected: expected{reasons: []string{ExclusionReasonAdvancePayment}},
		},
		"should split the previous invoice payment from the advances of this invoice": {
			input: input{amounts: []money.Cents{15000, 17844, 4900}, previousPaid: paid(17844)},
			expected: expected{reasons: []string{
				ExclusionReasonAdvancePayment, ExclusionReasonInvoicePayment, ExclusionReasonAdvancePayment,
			}},
		},
		"should match only the first line when two lines carry the previous invoice paid amount": {
			input: input{amounts: []money.Cents{17844, 17844}, previousPaid: paid(17844)},
			expected: expected{reasons: []string{
				ExclusionReasonInvoicePayment, ExclusionReasonAdvancePayment,
			}},
		},
		"should match within the invoice total tolerance": {
			input:    input{amounts: []money.Cents{17845}, previousPaid: paid(17844)},
			expected: expected{reasons: []string{ExclusionReasonInvoicePayment}},
		},
		"should classify every line as invoice_payment when there is no reference": {
			input: input{amounts: []money.Cents{17844, 15000}, previousPaid: nil},
			expected: expected{reasons: []string{
				ExclusionReasonInvoicePayment, ExclusionReasonInvoicePayment,
			}},
		},
		"should return no reasons when there are no payment lines": {
			input:    input{amounts: []money.Cents{}, previousPaid: paid(17844)},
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
