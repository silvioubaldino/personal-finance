package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"personal-finance/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type classifyUsecaseMock struct {
	mock.Mock
	StatementUsecase
}

func (m *classifyUsecaseMock) Classify(_ context.Context, input domain.StatementClassifyInput) (domain.StatementClassifyResult, error) {
	args := m.Called(input)
	return args.Get(0).(domain.StatementClassifyResult), args.Error(1)
}

func TestStatementHandler_Classify(t *testing.T) {
	movements := []domain.ExtractedMovement{{Description: "ESTORNO", Amount: 3000}}

	type (
		input struct {
			body string
		}
		expected struct {
			status int
		}
	)

	tests := map[string]struct {
		// input
		input input
		// mocks
		mockSetup func(usecase *classifyUsecaseMock)
		// expected
		expected expected
	}{
		"should pass source_type to the usecase when it is sent": {
			input: input{body: `{"source_type":"invoice","movements":[{"description":"ESTORNO","amount":30}]}`},
			mockSetup: func(usecase *classifyUsecaseMock) {
				usecase.On("Classify", domain.StatementClassifyInput{SourceType: domain.DocInvoice, Movements: movements}).
					Return(domain.StatementClassifyResult{}, nil)
			},
			expected: expected{status: http.StatusOK},
		},
		"should return bad request when the usecase rejects the input": {
			input: input{body: `{"source_type":"other","movements":[{"description":"ESTORNO","amount":30}]}`},
			mockSetup: func(usecase *classifyUsecaseMock) {
				usecase.On("Classify", domain.StatementClassifyInput{SourceType: "other", Movements: movements}).
					Return(domain.StatementClassifyResult{}, domain.WrapInvalidInput(assert.AnError, "validate input"))
			},
			expected: expected{status: http.StatusBadRequest},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				usecase  = &classifyUsecaseMock{}
				router   = setupCreditCardRouter()
				recorder = httptest.NewRecorder()
				request  = httptest.NewRequest(http.MethodPost, "/v2/statements/classify", strings.NewReader(tc.input.body))
			)
			defer usecase.AssertExpectations(t)
			tc.mockSetup(usecase)
			request.Header.Set("Content-Type", "application/json")
			NewStatementHandlers(router, usecase)

			// Act
			router.ServeHTTP(recorder, request)

			// Assert
			assert.Equal(t, tc.expected.status, recorder.Code)
		})
	}
}
