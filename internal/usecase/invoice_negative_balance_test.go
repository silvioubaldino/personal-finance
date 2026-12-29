package usecase

import (
	"context"
	"personal-finance/internal/domain/money"
	"testing"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/domain/fixture"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestInvoice_PaymentWithoutBalance(t *testing.T) {
	dueDate := time.Date(2023, 10, 22, 0, 0, 0, 0, time.UTC)
	date := time.Date(2023, 10, 11, 0, 0, 0, 0, time.UTC)
	invoice := fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate), fixture.WithInvoiceAmount(-30000))

	type (
		input struct {
			pay func(uc Invoice) error
		}
		expected struct {
			err error
		}
	)

	settle := func(uc Invoice) error {
		_, err := uc.PayInvoice(context.Background(), fixture.InvoiceID, PayInvoiceInput{
			WalletID: fixture.DefaultWalletID, PaymentDate: &date,
		})
		return err
	}
	advance := func(uc Invoice) error {
		_, err := uc.AdvancePayment(context.Background(), fixture.InvoiceID, AdvancePaymentInput{
			Amount: 15000, WalletID: &fixture.DefaultWalletID, PaymentDate: &date,
		})
		return err
	}

	tests := map[string]struct {
		// input
		input input
		// mocks
		mockSetup func(invoiceRepo *MockInvoiceRepository, walletRepo *MockWalletRepository, movementRepo *MockMovementRepository, cardRepo *MockCreditCardRepository)
		// expected
		expected expected
	}{
		"should settle and leave the wallet negative when it has no balance": {
			input: input{pay: settle},
			mockSetup: func(invoiceRepo *MockInvoiceRepository, walletRepo *MockWalletRepository, movementRepo *MockMovementRepository, cardRepo *MockCreditCardRepository) {
				invoiceRepo.On("UpdateStatus", mock.Anything, mock.Anything, fixture.InvoiceID, true, &date, &fixture.DefaultWalletID).Return(invoice, nil)
				movementRepo.On("Add", mock.Anything, mock.Anything).Return(domain.Movement{}, nil)
				movementRepo.On("PayByInvoiceID", mock.Anything, fixture.InvoiceID).Return(nil)
				cardRepo.On("UpdateLimitDelta", mock.Anything, fixture.CreditCardID, money.Cents(30000)).Return(domain.CreditCard{}, nil)
				walletRepo.On("AddBalance", mock.Anything, &fixture.DefaultWalletID, money.Cents(-30000)).Return(nil)
			},
			expected: expected{},
		},
		"should pay in advance and leave the wallet negative when it has no balance": {
			input: input{pay: advance},
			mockSetup: func(_ *MockInvoiceRepository, walletRepo *MockWalletRepository, movementRepo *MockMovementRepository, cardRepo *MockCreditCardRepository) {
				movementRepo.On("Add", mock.Anything, mock.Anything).Return(domain.Movement{}, nil)
				cardRepo.On("UpdateLimitDelta", mock.Anything, fixture.CreditCardID, money.Cents(15000)).Return(domain.CreditCard{}, nil)
				walletRepo.On("AddBalance", mock.Anything, &fixture.DefaultWalletID, money.Cents(-15000)).Return(nil)
			},
			expected: expected{},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				invoiceRepo  = &MockInvoiceRepository{}
				walletRepo   = &MockWalletRepository{}
				movementRepo = &MockMovementRepository{}
				cardRepo     = &MockCreditCardRepository{}
				txManager    = &MockTransactionManager{}
				uc           = NewInvoice(invoiceRepo, cardRepo, walletRepo, movementRepo, txManager)
			)
			defer walletRepo.AssertExpectations(t)
			defer movementRepo.AssertExpectations(t)
			defer cardRepo.AssertExpectations(t)
			invoiceRepo.On("FindByID", fixture.InvoiceID).Return(invoice, nil)
			invoiceRepo.On("FindByIDForUpdate", mock.Anything, fixture.InvoiceID).Return(invoice, nil)
			movementRepo.On("FindAdvancePaymentsByInvoiceIDs", mock.Anything).Return(domain.MovementList{}, nil)
			walletRepo.On("FindByID", &fixture.DefaultWalletID).Return(fixture.WalletMock(fixture.WithWalletBalance(10000)), nil)
			txManager.On("WithTransaction", mock.Anything).Return(nil)
			tc.mockSetup(invoiceRepo, walletRepo, movementRepo, cardRepo)

			// Act
			err := tc.input.pay(uc)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
		})
	}
}
