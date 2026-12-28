package gateway

import (
	"testing"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestBuildCategoriesJSON(t *testing.T) {
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")

	type (
		input struct {
			categories []domain.Category
		}
		expected struct {
			json string
			err  error
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should mark is_income when the category is an income one": {
			input: input{categories: []domain.Category{{ID: &id, Description: "Salário", IsIncome: true}}},
			expected: expected{
				json: `[{"id":"11111111-1111-1111-1111-111111111111","name":"Salário","is_income":true,"subcategories":[]}]`,
			},
		},
		"should mark is_income false when the category is an expense one": {
			input: input{categories: []domain.Category{{ID: &id, Description: "Mercado"}}},
			expected: expected{
				json: `[{"id":"11111111-1111-1111-1111-111111111111","name":"Mercado","is_income":false,"subcategories":[]}]`,
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			categories := tc.input.categories

			// Act
			output, err := buildCategoriesJSON(categories)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.JSONEq(t, tc.expected.json, output)
		})
	}
}

func TestBuildClassificationPrompt(t *testing.T) {
	type (
		input struct {
			categories string
			movements  string
		}
		expected struct {
			fragment string
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should explain is_income when the prompt is built": {
			input:    input{categories: "[]", movements: "[]"},
			expected: expected{fragment: `"is_income" true indica categoria de receita e false indica categoria de despesa`},
		},
		"should carry the categories when the prompt is built": {
			input:    input{categories: `[{"is_income":true}]`, movements: "[]"},
			expected: expected{fragment: `[{"is_income":true}]`},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				categories = tc.input.categories
				movements  = tc.input.movements
			)

			// Act
			prompt := buildClassificationPrompt(categories, movements)

			// Assert
			assert.Contains(t, prompt, tc.expected.fragment)
		})
	}
}
