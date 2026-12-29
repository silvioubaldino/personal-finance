package usecase_test

import (
	"context"
	"personal-finance/internal/domain/money"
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

	extraction := func(documentType domain.DocumentType, total money.Cents, movements ...domain.ExtractedMovement) domain.StatementExtractResult {
		return domain.StatementExtractResult{
			DocumentType: documentType,
			Confidence:   0.95,
			InvoiceMeta:  &domain.InvoiceMeta{TotalAmount: &total},
			Movements:    movements,
		}
	}
	purchase := func(amount money.Cents) domain.ExtractedMovement {
		return domain.ExtractedMovement{Date: "2026-05-12", Description: "COMPRA", Amount: amount}
	}
	futureInstallment := domain.ExtractedMovement{
		Date:              "2026-09-03",
		Description:       "PARCELADO 3/3",
		Amount:            5000,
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
			amounts  []money.Cents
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
			input: input{gatewayResult: extraction(domain.DocInvoice, -6410, purchase(-10000), purchase(-3590))},
			mockSetup: func(*usecase.MockStatementCreditCardRepository) {
			},
			expected: expected{
				warnings: []domain.ExtractWarning{
					{Type: domain.WarningTotalAmountMismatch, Expected: "-64.10", Detected: "-135.90", ExpectedCents: centsPtr(-6410), DetectedCents: centsPtr(-13590)},
					{Type: domain.WarningPossibleSignError, MovementIndex: &second, Expected: "35.90", Detected: "-35.90", ExpectedCents: centsPtr(3590), DetectedCents: centsPtr(-3590)},
				},
				amounts: []money.Cents{-10000, -3590},
			},
		},
		"should point to index zero when the first line is the candidate": {
			input: input{gatewayResult: extraction(domain.DocInvoice, -13590, purchase(3590), purchase(-10000))},
			mockSetup: func(*usecase.MockStatementCreditCardRepository) {
			},
			expected: expected{
				warnings: []domain.ExtractWarning{
					{Type: domain.WarningTotalAmountMismatch, Expected: "-135.90", Detected: "-64.10", ExpectedCents: centsPtr(-13590), DetectedCents: centsPtr(-6410)},
					{Type: domain.WarningPossibleSignError, MovementIndex: &first, Expected: "-35.90", Detected: "35.90", ExpectedCents: centsPtr(-3590), DetectedCents: centsPtr(3590)},
				},
				amounts: []money.Cents{3590, -10000},
			},
		},
		"should only warn the mismatch when two lines are candidates": {
			input: input{gatewayResult: extraction(domain.DocInvoice, -10000, purchase(-10000), purchase(-3590), purchase(-3590))},
			mockSetup: func(*usecase.MockStatementCreditCardRepository) {
			},
			expected: expected{
				warnings: []domain.ExtractWarning{
					{Type: domain.WarningTotalAmountMismatch, Expected: "-100.00", Detected: "-171.80", ExpectedCents: centsPtr(-10000), DetectedCents: centsPtr(-17180)},
				},
				amounts: []money.Cents{-10000, -3590, -3590},
			},
		},
		"should only warn the mismatch when the candidate is a future installment": {
			input: input{
				creditCardID:  &creditCardID,
				gatewayResult: extraction(domain.DocInvoice, -15000, purchase(-10000), futureInstallment),
			},
			mockSetup: func(ccRepo *usecase.MockStatementCreditCardRepository) {
				ccRepo.On("FindByID", creditCardID).Return(creditCard, nil)
			},
			expected: expected{
				warnings: []domain.ExtractWarning{
					{Type: domain.WarningTotalAmountMismatch, Expected: "-150.00", Detected: "-50.00", ExpectedCents: centsPtr(-15000), DetectedCents: centsPtr(-5000)},
					{Type: domain.WarningFutureInstallmentExcluded},
				},
				amounts: []money.Cents{-10000, 5000},
			},
		},
		"should not warn when the total matches": {
			input: input{gatewayResult: extraction(domain.DocInvoice, -13590, purchase(-10000), purchase(-3590))},
			mockSetup: func(*usecase.MockStatementCreditCardRepository) {
			},
			expected: expected{amounts: []money.Cents{-10000, -3590}},
		},
		"should not warn on bank statements": {
			input: input{gatewayResult: extraction(domain.DocStatement, -6410, purchase(-10000), purchase(-3590))},
			mockSetup: func(*usecase.MockStatementCreditCardRepository) {
			},
			expected: expected{amounts: []money.Cents{-10000, -3590}},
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
			amounts := make([]money.Cents, 0, len(result.Movements))
			for _, m := range result.Movements {
				amounts = append(amounts, m.Amount)
			}
			assert.Equal(t, tc.expected.amounts, amounts)
		})
	}
}

func centsPtr(v money.Cents) *money.Cents { return &v }
