package gateway

import (
	"context"
	"errors"
	"testing"

	"personal-finance/internal/domain/money"

	"github.com/stretchr/testify/assert"
)

func TestReadWithRecheck(t *testing.T) {
	const (
		// O dia 01 vem partido pela virada de página, com o total só na primeira metade.
		splitDay = `{"document_type":"statement","days":[
			{"date":"2026-12-01","sections":[{"direction":"out","declared_total":30,"movements":[{"description":"A","amount":10,"amount_text":"10,00"}]}]},
			{"date":"2026-12-01","sections":[{"direction":"out","movements":[{"description":"B","amount":-20}]}]},
			{"date":"2026-12-02","sections":[{"direction":"in","declared_total":5,"movements":[{"description":"C","amount":5}]}]}]}`
		missingLine = `{"document_type":"statement","days":[
			{"date":"2026-12-01","sections":[{"direction":"out","declared_total":30,"movements":[{"description":"A","amount":-10}]}]}]}`
	)

	type (
		input struct {
			readings []string
			errs     []error
		}
		expected struct {
			dates   []string
			amounts []money.Cents
			reads   int
			err     error
		}
	)

	readErr := errors.New("boom")
	complete := expected{
		dates:   []string{"2026-12-01", "2026-12-01", "2026-12-02"},
		amounts: []money.Cents{-1000, -2000, 500},
	}
	incomplete := expected{dates: []string{"2026-12-01"}, amounts: []money.Cents{-1000}, reads: 2}

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should date lines by their group and read once when totals match": {
			input:    input{readings: []string{splitDay}},
			expected: expected{dates: complete.dates, amounts: complete.amounts, reads: 1},
		},
		"should keep the second reading when it fixes the totals": {
			input:    input{readings: []string{missingLine, splitDay}},
			expected: expected{dates: complete.dates, amounts: complete.amounts, reads: 2},
		},
		"should keep the first reading when the totals still differ": {
			input:    input{readings: []string{missingLine, missingLine}},
			expected: incomplete,
		},
		"should keep the first reading when the second one fails": {
			input:    input{readings: []string{missingLine, ""}, errs: []error{nil, readErr}},
			expected: incomplete,
		},
		"should return the error when the first reading fails": {
			input:    input{readings: []string{""}, errs: []error{readErr}},
			expected: expected{reads: 1, err: readErr},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			reads := 0
			read := func() (string, error) {
				i := reads
				reads++
				if i < len(tc.input.errs) && tc.input.errs[i] != nil {
					return "", tc.input.errs[i]
				}
				return tc.input.readings[i], nil
			}

			// Act
			result, err := readWithRecheck(context.Background(), read)

			// Assert
			var dates []string
			var amounts []money.Cents
			for _, m := range result.Movements {
				dates = append(dates, m.Date)
				amounts = append(amounts, m.Amount)
			}
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.reads, reads)
			assert.Equal(t, tc.expected.dates, dates)
			assert.Equal(t, tc.expected.amounts, amounts)
		})
	}
}
