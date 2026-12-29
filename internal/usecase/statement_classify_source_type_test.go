package usecase

import (
	"testing"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestStatementUseCase_Classify_SourceType(t *testing.T) {
	var (
		expenseID = uuid.New()
		incomeID  = uuid.New()
		unknownID = uuid.New()
		subID     = uuid.New()

		expense    = domain.Category{ID: &expenseID, Description: "Alimentação"}
		income     = domain.Category{ID: &incomeID, Description: "Salário", IsIncome: true}
		categories = []domain.Category{expense, income}

		refund = domain.ExtractedMovement{Description: "ESTORNO", Amount: 3000, Date: "2024-01-15"}
		entry  = domain.ExtractedMovement{Description: "PIX RECEBIDO", Amount: 5000, Date: "2024-01-15"}
		outlay = domain.ExtractedMovement{Description: "MERCADO", Amount: -2000, Date: "2024-01-15"}
	)

	history := func(movement domain.ExtractedMovement, categoryID uuid.UUID) domain.CategorySuggestion {
		return domain.CategorySuggestion{
			Description: movement.Description, CategoryID: &categoryID, SubCategoryID: &subID,
			Confidence: 1.0, Source: "history",
		}
	}
	ai := func(movement domain.ExtractedMovement, categoryID uuid.UUID) domain.CategorySuggestion {
		return domain.CategorySuggestion{
			Description: movement.Description, CategoryID: &categoryID, SubCategoryID: &subID,
			Confidence: 0.9, Source: "ai",
		}
	}
	discarded := func(movement domain.ExtractedMovement) domain.CategorySuggestion {
		return domain.CategorySuggestion{Description: movement.Description, Source: "ai"}
	}
	remembers := func(repo *MockStatementMovementRepository, description string, categoryID uuid.UUID) {
		repo.On("FindRecentCategorizedByNormalizedDescription", description).Return(categoryID, subID, nil)
	}
	forgets := func(repo *MockStatementMovementRepository, description string) {
		repo.On("FindRecentCategorizedByNormalizedDescription", description).Return(nil, nil, nil)
	}
	answers := func(gw *MockStatementClassificationGateway, movements []domain.ExtractedMovement, offered []domain.Category, suggestions ...domain.CategorySuggestion) {
		gw.On("ClassifyMovements", movements, offered).Return(suggestions, nil)
	}

	type (
		input struct {
			sourceType domain.DocumentType
			movements  []domain.ExtractedMovement
		}
		expected struct {
			suggestions []domain.CategorySuggestion
			err         error
		}
	)

	tests := map[string]struct {
		// input
		input input
		// mocks
		mockSetup func(gw *MockStatementClassificationGateway, repo *MockStatementMovementRepository)
		// expected
		expected expected
	}{
		"should suggest the expense history when an invoice refund has it": {
			input: input{sourceType: domain.DocInvoice, movements: []domain.ExtractedMovement{refund}},
			mockSetup: func(_ *MockStatementClassificationGateway, repo *MockStatementMovementRepository) {
				remembers(repo, "estorno", expenseID)
			},
			expected: expected{suggestions: []domain.CategorySuggestion{history(refund, expenseID)}},
		},
		"should ask the AI when an invoice line has an income history": {
			input: input{sourceType: domain.DocInvoice, movements: []domain.ExtractedMovement{refund}},
			mockSetup: func(gw *MockStatementClassificationGateway, repo *MockStatementMovementRepository) {
				remembers(repo, "estorno", incomeID)
				answers(gw, []domain.ExtractedMovement{refund}, []domain.Category{expense}, ai(refund, expenseID))
			},
			expected: expected{suggestions: []domain.CategorySuggestion{ai(refund, expenseID)}},
		},
		"should offer only expense categories to the AI when the source is an invoice": {
			input: input{sourceType: domain.DocInvoice, movements: []domain.ExtractedMovement{outlay}},
			mockSetup: func(gw *MockStatementClassificationGateway, repo *MockStatementMovementRepository) {
				forgets(repo, "mercado")
				answers(gw, []domain.ExtractedMovement{outlay}, []domain.Category{expense}, ai(outlay, expenseID))
			},
			expected: expected{suggestions: []domain.CategorySuggestion{ai(outlay, expenseID)}},
		},
		"should ask the AI when a statement entry has an expense history": {
			input: input{sourceType: domain.DocStatement, movements: []domain.ExtractedMovement{entry}},
			mockSetup: func(gw *MockStatementClassificationGateway, repo *MockStatementMovementRepository) {
				remembers(repo, "pix recebido", expenseID)
				answers(gw, []domain.ExtractedMovement{entry}, categories, ai(entry, incomeID))
			},
			expected: expected{suggestions: []domain.CategorySuggestion{ai(entry, incomeID)}},
		},
		"should ask the AI when a statement outlay has an income history": {
			input: input{sourceType: domain.DocStatement, movements: []domain.ExtractedMovement{outlay}},
			mockSetup: func(gw *MockStatementClassificationGateway, repo *MockStatementMovementRepository) {
				remembers(repo, "mercado", incomeID)
				answers(gw, []domain.ExtractedMovement{outlay}, categories, ai(outlay, expenseID))
			},
			expected: expected{suggestions: []domain.CategorySuggestion{ai(outlay, expenseID)}},
		},
		"should discard the AI category when it contradicts a statement line": {
			input: input{sourceType: domain.DocStatement, movements: []domain.ExtractedMovement{entry}},
			mockSetup: func(gw *MockStatementClassificationGateway, repo *MockStatementMovementRepository) {
				forgets(repo, "pix recebido")
				answers(gw, []domain.ExtractedMovement{entry}, categories, ai(entry, expenseID))
			},
			expected: expected{suggestions: []domain.CategorySuggestion{discarded(entry)}},
		},
		"should discard the AI category when it is an income one on an invoice": {
			input: input{sourceType: domain.DocInvoice, movements: []domain.ExtractedMovement{refund}},
			mockSetup: func(gw *MockStatementClassificationGateway, repo *MockStatementMovementRepository) {
				forgets(repo, "estorno")
				answers(gw, []domain.ExtractedMovement{refund}, []domain.Category{expense}, ai(refund, incomeID))
			},
			expected: expected{suggestions: []domain.CategorySuggestion{discarded(refund)}},
		},
		"should discard the AI category when it does not exist": {
			input: input{sourceType: domain.DocStatement, movements: []domain.ExtractedMovement{outlay}},
			mockSetup: func(gw *MockStatementClassificationGateway, repo *MockStatementMovementRepository) {
				forgets(repo, "mercado")
				answers(gw, []domain.ExtractedMovement{outlay}, categories, ai(outlay, unknownID))
			},
			expected: expected{suggestions: []domain.CategorySuggestion{discarded(outlay)}},
		},
		"should not filter the history when the source type is absent": {
			input: input{movements: []domain.ExtractedMovement{outlay}},
			mockSetup: func(_ *MockStatementClassificationGateway, repo *MockStatementMovementRepository) {
				remembers(repo, "mercado", incomeID)
			},
			expected: expected{suggestions: []domain.CategorySuggestion{history(outlay, incomeID)}},
		},
		"should not filter the AI when the source type is absent": {
			input: input{movements: []domain.ExtractedMovement{outlay}},
			mockSetup: func(gw *MockStatementClassificationGateway, repo *MockStatementMovementRepository) {
				forgets(repo, "mercado")
				answers(gw, []domain.ExtractedMovement{outlay}, categories, ai(outlay, incomeID))
			},
			expected: expected{suggestions: []domain.CategorySuggestion{ai(outlay, incomeID)}},
		},
		"should keep the order when history and AI are mixed": {
			input: input{sourceType: domain.DocStatement, movements: []domain.ExtractedMovement{entry, outlay, refund}},
			mockSetup: func(gw *MockStatementClassificationGateway, repo *MockStatementMovementRepository) {
				forgets(repo, "pix recebido")
				remembers(repo, "mercado", expenseID)
				forgets(repo, "estorno")
				answers(gw, []domain.ExtractedMovement{entry, refund}, categories, ai(entry, incomeID), ai(refund, expenseID))
			},
			expected: expected{suggestions: []domain.CategorySuggestion{
				ai(entry, incomeID), history(outlay, expenseID), discarded(refund),
			}},
		},
		"should keep one suggestion per line when the gateway fails": {
			input: input{sourceType: domain.DocInvoice, movements: []domain.ExtractedMovement{refund, outlay}},
			mockSetup: func(gw *MockStatementClassificationGateway, repo *MockStatementMovementRepository) {
				remembers(repo, "estorno", expenseID)
				forgets(repo, "mercado")
				gw.On("ClassifyMovements", []domain.ExtractedMovement{outlay}, []domain.Category{expense}).
					Return([]domain.CategorySuggestion(nil), assert.AnError)
			},
			expected: expected{suggestions: []domain.CategorySuggestion{history(refund, expenseID), {}}},
		},
		"should return ErrInvalidInput when the source type is unknown": {
			input:     input{sourceType: domain.DocUnknown, movements: []domain.ExtractedMovement{outlay}},
			mockSetup: func(*MockStatementClassificationGateway, *MockStatementMovementRepository) {},
			expected:  expected{err: domain.ErrInvalidInput},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				gateway    = &MockStatementClassificationGateway{}
				movements  = &MockStatementMovementRepository{}
				categoryDB = &MockStatementCategoryRepository{}
				uc         = newStatementUseCase(nil, gateway, movements, categoryDB)
				input      = domain.StatementClassifyInput{SourceType: tc.input.sourceType, Movements: tc.input.movements}
			)
			defer gateway.AssertExpectations(t)
			defer movements.AssertExpectations(t)
			categoryDB.On("FindAll").Return(categories, nil).Maybe()
			tc.mockSetup(gateway, movements)

			// Act
			result, err := uc.Classify(authedCtx(), input)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.suggestions, result.Suggestions)
		})
	}
}
