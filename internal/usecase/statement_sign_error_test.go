package usecase_test

import (
	"context"
	"testing"

	"personal-finance/internal/domain"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/internal/usecase"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestStatementUseCase_Extract_PossibleSignError(t *testing.T) {
	var (
		creditCardID = uuid.New()
		creditCard   = domain.CreditCard{ID: &creditCardID, ClosingDay: 3, DueDay: 10}
		rawBytes     = []byte("file-bytes")
		first        = 0
		second       = 1
		installment  = 3
	)

	extraction := func(documentType domain.DocumentType, total float64, movements ...domain.ExtractedMovement) domain.StatementExtractResult {
		return domain.StatementExtractResult{
			DocumentType: documentType,
			Confidence:   0.95,
			InvoiceMeta:  &domain.InvoiceMeta{TotalAmount: &total},
			Movements:    movements,
		}
	}
	purchase := func(amount float64) domain.ExtractedMovement {
		return domain.ExtractedMovement{Date: "2026-05-12", Description: "COMPRA", Amount: amount}
	}
	futureInstallment := domain.ExtractedMovement{
		Date:              "2026-09-03",
		Description:       "PARCELADO 3/3",
		Amount:            50,
		InstallmentNumber: &installment,
		TotalInstallments: &installment,
	}

	type (
		input struct {
			gatewayResult domain.StatementExtractResult
			creditCardID  *uuid.UUID
		}
		expected struct {
			warnings []domain.ExtractWarning
			amounts  []float64
			err      error
		}
	)

	tests := map[string]struct {
		// input
		input input
		// mocks
		mockSetup func(*usecase.MockStatementCreditCardRepository)
		// expected
		expected expected
	}{
		"should point to the line alongside the mismatch without changing it": {
			input: input{gatewayResult: extraction(domain.DocInvoice, -64.10, purchase(-100), purchase(-35.90))},
			mockSetup: func(*usecase.MockStatementCreditCardRepository) {
			},
			expected: expected{
				warnings: []domain.ExtractWarning{
					{Type: domain.WarningTotalAmountMismatch, Expected: "-64.10", Detected: "-135.90"},
					{Type: domain.WarningPossibleSignError, MovementIndex: &second, Expected: "35.90", Detected: "-35.90"},
				},
				amounts: []float64{-100, -35.90},
			},
		},
		"should point to index zero when the first line is the candidate": {
			input: input{gatewayResult: extraction(domain.DocInvoice, -135.90, purchase(35.90), purchase(-100))},
			mockSetup: func(*usecase.MockStatementCreditCardRepository) {
			},
			expected: expected{
				warnings: []domain.ExtractWarning{
					{Type: domain.WarningTotalAmountMismatch, Expected: "-135.90", Detected: "-64.10"},
					{Type: domain.WarningPossibleSignError, MovementIndex: &first, Expected: "-35.90", Detected: "35.90"},
				},
				amounts: []float64{35.90, -100},
			},
		},
		"should only warn the mismatch when two lines are candidates": {
			input: input{gatewayResult: extraction(domain.DocInvoice, -100, purchase(-100), purchase(-35.90), purchase(-35.90))},
			mockSetup: func(*usecase.MockStatementCreditCardRepository) {
			},
			expected: expected{
				warnings: []domain.ExtractWarning{
					{Type: domain.WarningTotalAmountMismatch, Expected: "-100.00", Detected: "-171.80"},
				},
				amounts: []float64{-100, -35.90, -35.90},
			},
		},
		"should only warn the mismatch when the candidate is a future installment": {
			input: input{
				creditCardID:  &creditCardID,
				gatewayResult: extraction(domain.DocInvoice, -150, purchase(-100), futureInstallment),
			},
			mockSetup: func(ccRepo *usecase.MockStatementCreditCardRepository) {
				ccRepo.On("FindByID", creditCardID).Return(creditCard, nil)
			},
			expected: expected{
				warnings: []domain.ExtractWarning{
					{Type: domain.WarningTotalAmountMismatch, Expected: "-150.00", Detected: "-50.00"},
					{Type: domain.WarningFutureInstallmentExcluded},
				},
				amounts: []float64{-100, 50},
			},
		},
		"should not warn when the total matches": {
			input: input{gatewayResult: extraction(domain.DocInvoice, -135.90, purchase(-100), purchase(-35.90))},
			mockSetup: func(*usecase.MockStatementCreditCardRepository) {
			},
			expected: expected{amounts: []float64{-100, -35.90}},
		},
		"should not warn on bank statements": {
			input: input{gatewayResult: extraction(domain.DocStatement, -64.10, purchase(-100), purchase(-35.90))},
			mockSetup: func(*usecase.MockStatementCreditCardRepository) {
			},
			expected: expected{amounts: []float64{-100, -35.90}},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				visionGw = &usecase.MockStatementVisionGateway{}
				ccRepo   = &usecase.MockStatementCreditCardRepository{}
				uc       = usecase.NewStatementUseCase(visionGw, nil, nil, nil, nil, nil, nil, nil, ccRepo, nil, nil, nil)
				ctx      = context.WithValue(context.Background(), authentication.UserID, "user-123")
			)
			defer visionGw.AssertExpectations(t)
			defer ccRepo.AssertExpectations(t)
			visionGw.On("ExtractMovements", rawBytes, "application/pdf", "").
				Return(tc.input.gatewayResult, nil)
			tc.mockSetup(ccRepo)

			// Act
			result, err := uc.Extract(ctx, rawBytes, "application/pdf", "", "", tc.input.creditCardID)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.warnings, result.Warnings)
			amounts := make([]float64, 0, len(result.Movements))
			for _, m := range result.Movements {
				amounts = append(amounts, m.Amount)
			}
			assert.Equal(t, tc.expected.amounts, amounts)
		})
	}
}
