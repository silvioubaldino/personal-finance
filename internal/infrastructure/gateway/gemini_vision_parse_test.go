package gateway

import (
	"encoding/json"
	"fmt"
	"personal-finance/internal/domain/money"
	"strings"
	"testing"

	"personal-finance/internal/domain"

	"github.com/stretchr/testify/assert"
)

func TestParseExtractionResponse_PrintedSign(t *testing.T) {
	type (
		input struct {
			response string
		}
		expected struct {
			amounts []money.Cents
			err     error
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should turn the Inter plus line into credit": {
			input: input{response: `{"document_type":"invoice","movements":[
				{"date":"2026-07-01","description":"ESTORNO","amount":-35.90,"amount_text":"+ R$ 35,90"}]}`},
			expected: expected{amounts: []money.Cents{3590}},
		},
		"should fix swapped signs on a statement": {
			input: input{response: "```json\n" + `{"document_type":"statement","movements":[
				{"date":"2026-07-01","description":"ENTRADA","amount":-50,"amount_text":"+ R$ 50,00"},
				{"date":"2026-07-02","description":"SAIDA","amount":20,"amount_text":"- R$ 20,00"}]}` + "\n```"},
			expected: expected{amounts: []money.Cents{5000, -2000}},
		},
		"should keep the model amount of invoice purchases": {
			input: input{response: `{"document_type":"invoice","movements":[
				{"date":"2026-07-01","description":"COMPRA","amount":-80,"amount_text":"R$ 80,00"},
				{"date":"2026-07-02","description":"COMPRA","amount":-80,"amount_text":"- R$ 80,00"}]}`},
			expected: expected{amounts: []money.Cents{-8000, -8000}},
		},
		"should keep the model amount when amount_text is missing or not a string": {
			input: input{response: `{"document_type":"statement","movements":[
				{"date":"2026-07-01","description":"A","amount":-1},
				{"date":"2026-07-01","description":"B","amount":-2,"amount_text":2},
				{"date":"2026-07-01","description":"C","amount":-3,"amount_text":null},
				{"date":"2026-07-01","description":"D","amount":-4,"amount_text":{"value":"+ 4"}},
				{"date":"2026-07-01","description":"E","amount":-5,"amount_text":["+ 5"]}]}`},
			expected: expected{amounts: []money.Cents{-100, -200, -300, -400, -500}},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Act
			result, err := parseExtractionResponse(tc.input.response)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.amounts, amountsOf(result))
		})
	}
}

func TestParseExtractionResponse_DoesNotExposeModelText(t *testing.T) {
	type (
		input struct {
			response string
		}
		expected struct {
			failed bool
			absent string
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should not include the response in the parse error": {
			input:    input{response: `{"movements":[{"amount_text":"+ R$ 35,90"`},
			expected: expected{failed: true, absent: "35,90"},
		},
		"should not include amount_text in the result": {
			input: input{response: `{"document_type":"invoice","movements":[
				{"date":"2026-07-01","description":"ESTORNO","amount":-35.90,"amount_text":"+ R$ 35,90"}]}`},
			expected: expected{absent: "amount_text"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Act
			result, err := parseExtractionResponse(tc.input.response)
			serialized, marshalErr := json.Marshal(result)

			// Assert
			assert.ErrorIs(t, marshalErr, nil)
			assert.Equal(t, tc.expected.failed, err != nil)
			assert.NotContains(t, string(serialized)+fmt.Sprint(err), tc.expected.absent)
		})
	}
}

func TestSelectPrompt_AmountText(t *testing.T) {
	type (
		input struct {
			sourceType string
		}
		expected struct {
			mentions int
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should ask for amount_text on statements": {
			input:    input{sourceType: "statement"},
			expected: expected{mentions: 1},
		},
		"should ask for amount_text on invoices": {
			input:    input{sourceType: "invoice"},
			expected: expected{mentions: 1},
		},
		"should ask for amount_text on both auto detection branches": {
			input:    input{sourceType: ""},
			expected: expected{mentions: 2},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Act
			prompt := selectPrompt(tc.input.sourceType)

			// Assert
			assert.Equal(t, tc.expected.mentions, strings.Count(prompt, amountTextInstruction))
		})
	}
}

func amountsOf(result domain.StatementExtractResult) []money.Cents {
	var amounts []money.Cents
	for _, m := range result.Movements {
		amounts = append(amounts, m.Amount)
	}
	return amounts
}
