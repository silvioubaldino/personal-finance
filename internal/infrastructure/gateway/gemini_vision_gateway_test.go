package gateway

import (
	"encoding/json"
	"testing"

	"personal-finance/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFlexibleFloat64_UnmarshalJSON(t *testing.T) {
	type (
		input struct {
			data string
		}
		expected struct {
			output  flexibleFloat64
			wantErr bool
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should parse a plain JSON number": {
			input:    input{data: `-3450.27`},
			expected: expected{output: -3450.27, wantErr: false},
		},
		"should parse a number quoted as a string": {
			input:    input{data: `"6035.06"`},
			expected: expected{output: 6035.06, wantErr: false},
		},
		"should parse a string using comma as the decimal separator": {
			input:    input{data: `"6035,06"`},
			expected: expected{output: 6035.06, wantErr: false},
		},
		"should return error when value is neither a number nor a string": {
			input:    input{data: `{"nested":true}`},
			expected: expected{output: 0, wantErr: true},
		},
		"should return error when the string is not a valid number": {
			input:    input{data: `"not-a-number"`},
			expected: expected{output: 0, wantErr: true},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var output flexibleFloat64

			// Act
			err := output.UnmarshalJSON([]byte(tc.input.data))

			// Assert
			assert.Equal(t, tc.expected.output, output)
			assert.Equal(t, tc.expected.wantErr, err != nil)
		})
	}
}

func TestGeminiExtractedMovement_ResolveDescription(t *testing.T) {
	type input struct {
		response string
		docType  domain.DocumentType
	}

	tests := map[string]struct {
		input    input
		expected string
	}{
		"should use the recipient name on a sent pix": {
			input: input{
				response: `{"description":"Transferência enviada pelo Pix","counterparty":"Fulano de Tal"}`,
				docType:  domain.DocStatement,
			},
			expected: "Fulano de Tal",
		},
		"should use the payer name on a received pix": {
			input: input{
				response: `{"description":"Transferência recebida pelo Pix","counterparty":"Beltrana Exemplo"}`,
				docType:  domain.DocStatement,
			},
			expected: "Beltrana Exemplo",
		},
		"should drop document, bank and account after a person name": {
			input: input{
				response: `{"description":"Transferência enviada pelo Pix","counterparty":"Fulano de\nTal - •••.000.000-•• - BANCO EXEMPLO (0000)\nAgência: 1 Conta: 1-0"}`,
				docType:  domain.DocStatement,
			},
			expected: "Fulano de Tal",
		},
		"should drop company document and keep a hyphenated company name": {
			input: input{
				response: `{"description":"Transferência enviada pelo Pix","counterparty":"Loja Exemplo - Filial Sul - 00.000.000/0001-00 - BANCO EXEMPLO"}`,
				docType:  domain.DocStatement,
			},
			expected: "Loja Exemplo - Filial Sul",
		},
		"should drop account details when there is no document": {
			input: input{
				response: `{"description":"Transferência Recebida","counterparty":"Beltrana Exemplo Agência: 1 Conta: 1-0"}`,
				docType:  domain.DocStatement,
			},
			expected: "Beltrana Exemplo",
		},
		"should keep the description when there is no counterparty": {
			input: input{
				response: `{"description":"Aplicação RDB"}`,
				docType:  domain.DocStatement,
			},
			expected: "Aplicação RDB",
		},
		"should keep the description of a card bill payment flagged by the model": {
			input: input{
				response: `{"description":"Pagamento de boleto efetuado","counterparty":"Emissor Exemplo","is_card_payment":true}`,
				docType:  domain.DocStatement,
			},
			expected: "Pagamento de boleto efetuado",
		},
		"should keep the description of a card bill payment recognized by its text": {
			input: input{
				response: `{"description":"Pagamento de fatura","counterparty":"Emissor Exemplo"}`,
				docType:  domain.DocStatement,
			},
			expected: "Pagamento de fatura",
		},
		"should keep the description on invoices": {
			input: input{
				response: `{"description":"Loja Exemplo Parcela 1/2","counterparty":"Loja Exemplo"}`,
				docType:  domain.DocInvoice,
			},
			expected: "Loja Exemplo Parcela 1/2",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var movement geminiExtractedMovement
			require.NoError(t, json.Unmarshal([]byte(tc.input.response), &movement))

			// Act
			description := movement.resolveDescription(tc.input.docType)

			// Assert
			assert.Equal(t, tc.expected, description)
		})
	}
}
