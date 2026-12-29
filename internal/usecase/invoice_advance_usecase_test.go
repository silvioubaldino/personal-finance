package usecase

import (
	"context"
	"errors"
	"personal-finance/internal/domain/money"
	"testing"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/domain/fixture"
	"personal-finance/internal/infrastructure/repository"
	"personal-finance/pkg/clock"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

var advanceMovementID = uuid.MustParse("99999999-9999-9999-9999-999999999999")

func advanceMovement(amount money.Cents, date time.Time) domain.Movement {
	return fixture.MovementMock(
		fixture.WithMovementID(advanceMovementID),
		fixture.WithMovementAmount(amount),
		fixture.WithMovementDate(date),
		fixture.WithMovementType(domain.TypePaymentInvoiceAdvancePayment),
		fixture.WithMovementWalletID(fixture.DefaultWalletID),
		fixture.WithMovementInvoiceID(&fixture.InvoiceID),
		fixture.WithMovementCreditCardID(&fixture.CreditCardID),
		fixture.WithMovementIsPaid(true),
	)
}

func TestInvoice_AdvancePayment(t *testing.T) {
	dueDate := time.Date(2023, 10, 22, 0, 0, 0, 0, time.UTC)
	advanceDate := time.Date(2023, 10, 11, 0, 0, 0, 0, time.UTC)

	type setup struct {
		invoice  domain.Invoice
		existing domain.MovementList
	}

	tests := map[string]struct {
		setup         setup
		input         AdvancePaymentInput
		ctx           context.Context
		expectWrite   bool
		expectedDebit money.Cents
		expectedError error
		expected      func(t *testing.T, invoice domain.Invoice)
	}{
		"should register advance payment debiting wallet and releasing limit": {
			setup: setup{invoice: fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate))},
			input: AdvancePaymentInput{Amount: 15000, WalletID: &fixture.DefaultWalletID, PaymentDate: &advanceDate},
			ctx:   context.Background(),

			expectWrite:   true,
			expectedDebit: -15000,
			expected: func(t *testing.T, invoice domain.Invoice) {
				assert.Equal(t, money.Cents(-150000), invoice.Amount)
				assert.False(t, invoice.IsPaid)
			},
		},
		"should normalize negative amount and default wallet to invoice wallet": {
			setup: setup{invoice: fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate), func(i *domain.Invoice) { i.WalletID = &fixture.DefaultWalletID })},
			input: AdvancePaymentInput{Amount: -15000, PaymentDate: &advanceDate},
			ctx:   context.Background(),

			expectWrite:   true,
			expectedDebit: -15000,
		},
		"should default payment date to today": {
			setup: setup{invoice: fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate))},
			input: AdvancePaymentInput{Amount: 15000, WalletID: &fixture.DefaultWalletID},
			ctx:   clock.WithNow(context.Background(), advanceDate),

			expectWrite:   true,
			expectedDebit: -15000,
		},
		"should accept a second advance below the remaining amount": {
			setup: setup{
				invoice:  fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate)),
				existing: domain.MovementList{advanceMovement(-100000, advanceDate)},
			},
			input: AdvancePaymentInput{Amount: 49999, WalletID: &fixture.DefaultWalletID, PaymentDate: &advanceDate},
			ctx:   context.Background(),

			expectWrite:   true,
			expectedDebit: -49999,
		},
		"should accept advance on the due date": {
			setup: setup{invoice: fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate))},
			input: AdvancePaymentInput{Amount: 15000, WalletID: &fixture.DefaultWalletID, PaymentDate: &dueDate},
			ctx:   context.Background(),

			expectWrite:   true,
			expectedDebit: -15000,
		},
		"should reject paid invoice": {
			setup:         setup{invoice: fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate), fixture.WithInvoiceIsPaid(true))},
			input:         AdvancePaymentInput{Amount: 15000, WalletID: &fixture.DefaultWalletID, PaymentDate: &advanceDate},
			ctx:           context.Background(),
			expectedError: ErrAdvanceInvoiceAlreadyPaid,
		},
		"should reject zero amount": {
			setup:         setup{invoice: fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate))},
			input:         AdvancePaymentInput{Amount: 0, WalletID: &fixture.DefaultWalletID, PaymentDate: &advanceDate},
			ctx:           context.Background(),
			expectedError: ErrInvalidAdvancePaymentAmount,
		},
		"should reject amount equal to the remaining amount": {
			setup:         setup{invoice: fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate))},
			input:         AdvancePaymentInput{Amount: 150000, WalletID: &fixture.DefaultWalletID, PaymentDate: &advanceDate},
			ctx:           context.Background(),
			expectedError: ErrAdvancePaymentSettlesInvoice,
		},
		"should reject amount above the remaining amount (no credit balance)": {
			setup:         setup{invoice: fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate))},
			input:         AdvancePaymentInput{Amount: 160000, WalletID: &fixture.DefaultWalletID, PaymentDate: &advanceDate},
			ctx:           context.Background(),
			expectedError: ErrAdvancePaymentSettlesInvoice,
		},
		"should compare against the remaining amount after previous advances": {
			setup: setup{
				invoice:  fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate)),
				existing: domain.MovementList{advanceMovement(-100000, advanceDate)},
			},
			input:         AdvancePaymentInput{Amount: 50000, WalletID: &fixture.DefaultWalletID, PaymentDate: &advanceDate},
			ctx:           context.Background(),
			expectedError: ErrAdvancePaymentSettlesInvoice,
		},
		"should reject payment date after due date": {
			setup:         setup{invoice: fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate))},
			input:         AdvancePaymentInput{Amount: 15000, WalletID: &fixture.DefaultWalletID, PaymentDate: ptr(dueDate.AddDate(0, 0, 1))},
			ctx:           context.Background(),
			expectedError: ErrAdvancePaymentAfterDueDate,
		},
		"should reject when there is no wallet at all": {
			setup:         setup{invoice: fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate))},
			input:         AdvancePaymentInput{Amount: 15000, PaymentDate: &advanceDate},
			ctx:           context.Background(),
			expectedError: ErrInvoiceWithoutWallet,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			invoiceRepo := &MockInvoiceRepository{}
			creditCardRepo := &MockCreditCardRepository{}
			walletRepo := &MockWalletRepository{}
			txManager := &MockTransactionManager{}
			movementRepo := &MockMovementRepository{}

			invoiceRepo.On("FindByID", fixture.InvoiceID).Return(tc.setup.invoice, nil)
			invoiceRepo.On("FindByIDForUpdate", mock.Anything, fixture.InvoiceID).Return(tc.setup.invoice, nil).Maybe()
			txManager.On("WithTransaction", mock.Anything).Return(nil).Maybe()
			existing := tc.setup.existing
			if existing == nil {
				existing = domain.MovementList{}
			}
			movementRepo.On("FindAdvancePaymentsByInvoiceIDs", mock.Anything).Return(existing, nil).Maybe()

			if tc.expectWrite {
				wallet := fixture.WalletMock(fixture.WithWalletBalance(500000))
				walletRepo.On("FindByID", &fixture.DefaultWalletID).Return(wallet, nil)
				walletRepo.On("AddBalance", mock.Anything, &fixture.DefaultWalletID, tc.expectedDebit).Return(nil)
				movementRepo.On("Add", mock.Anything, mock.MatchedBy(func(m domain.Movement) bool {
					return m.TypePayment == domain.TypePaymentInvoiceAdvancePayment &&
						m.IsPaid &&
						m.Amount == tc.expectedDebit &&
						m.WalletID != nil && *m.WalletID == fixture.DefaultWalletID &&
						m.CreditCardInfo != nil && *m.CreditCardInfo.InvoiceID == fixture.InvoiceID
				})).Return(domain.Movement{}, nil)
				creditCardRepo.On("UpdateLimitDelta", mock.Anything, fixture.CreditCardID, -tc.expectedDebit).Return(domain.CreditCard{}, nil)
			}

			useCase := NewInvoice(invoiceRepo, creditCardRepo, walletRepo, movementRepo, txManager)

			result, err := useCase.AdvancePayment(tc.ctx, fixture.InvoiceID, tc.input)

			if tc.expectedError != nil {
				assert.ErrorIs(t, err, tc.expectedError)
				walletRepo.AssertNotCalled(t, "AddBalance", mock.Anything, mock.Anything, mock.Anything)
				movementRepo.AssertNotCalled(t, "Add", mock.Anything, mock.Anything)
				return
			}
			assert.NoError(t, err)
			if tc.expected != nil {
				tc.expected(t, result)
			}
			walletRepo.AssertExpectations(t)
			movementRepo.AssertExpectations(t)
			creditCardRepo.AssertExpectations(t)
		})
	}
}

func TestInvoice_AdvancePayment_Errors(t *testing.T) {
	dueDate := time.Date(2023, 10, 22, 0, 0, 0, 0, time.UTC)
	date := time.Date(2023, 10, 11, 0, 0, 0, 0, time.UTC)
	input := AdvancePaymentInput{Amount: 15000, WalletID: &fixture.DefaultWalletID, PaymentDate: &date}

	tests := map[string]struct {
		mockSetup     func(invoiceRepo *MockInvoiceRepository, walletRepo *MockWalletRepository, movementRepo *MockMovementRepository)
		expectedError error
	}{
		"should propagate invoice not found": {
			mockSetup: func(invoiceRepo *MockInvoiceRepository, walletRepo *MockWalletRepository, movementRepo *MockMovementRepository) {
				invoiceRepo.On("FindByID", fixture.InvoiceID).Return(domain.Invoice{}, repository.ErrInvoiceNotFound)
			},
			expectedError: repository.ErrInvoiceNotFound,
		},
		"should propagate wallet not found": {
			mockSetup: func(invoiceRepo *MockInvoiceRepository, walletRepo *MockWalletRepository, movementRepo *MockMovementRepository) {
				invoiceRepo.On("FindByID", fixture.InvoiceID).Return(fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate)), nil)
				invoiceRepo.On("FindByIDForUpdate", mock.Anything, fixture.InvoiceID).Return(fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate)), nil)
				movementRepo.On("FindAdvancePaymentsByInvoiceIDs", mock.Anything).Return(domain.MovementList{}, nil)
				walletRepo.On("FindByID", &fixture.DefaultWalletID).Return(domain.Wallet{}, repository.ErrWalletNotFound)
			},
			expectedError: repository.ErrWalletNotFound,
		},
		"should fail when the wallet has insufficient balance": {
			mockSetup: func(invoiceRepo *MockInvoiceRepository, walletRepo *MockWalletRepository, movementRepo *MockMovementRepository) {
				invoiceRepo.On("FindByID", fixture.InvoiceID).Return(fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate)), nil)
				invoiceRepo.On("FindByIDForUpdate", mock.Anything, fixture.InvoiceID).Return(fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate)), nil)
				movementRepo.On("FindAdvancePaymentsByInvoiceIDs", mock.Anything).Return(domain.MovementList{}, nil)
				walletRepo.On("FindByID", &fixture.DefaultWalletID).Return(fixture.WalletMock(fixture.WithWalletBalance(1000)), nil)
			},
			expectedError: domain.ErrWalletInsufficient,
		},
		"should propagate advance lookup failure": {
			mockSetup: func(invoiceRepo *MockInvoiceRepository, walletRepo *MockWalletRepository, movementRepo *MockMovementRepository) {
				invoiceRepo.On("FindByID", fixture.InvoiceID).Return(fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate)), nil)
				invoiceRepo.On("FindByIDForUpdate", mock.Anything, fixture.InvoiceID).Return(fixture.InvoiceMock(fixture.WithInvoiceDueDate(dueDate)), nil)
				movementRepo.On("FindAdvancePaymentsByInvoiceIDs", mock.Anything).Return(domain.MovementList{}, errors.New("db down"))
			},
			expectedError: errors.New("db down"),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			invoiceRepo := &MockInvoiceRepository{}
			walletRepo := &MockWalletRepository{}
			movementRepo := &MockMovementRepository{}
			tc.mockSetup(invoiceRepo, walletRepo, movementRepo)
			txManager := &MockTransactionManager{}
			txManager.On("WithTransaction", mock.Anything).Return(nil).Maybe()
			useCase := NewInvoice(invoiceRepo, &MockCreditCardRepository{}, walletRepo, movementRepo, txManager)

			_, err := useCase.AdvancePayment(context.Background(), fixture.InvoiceID, input)

			assert.Error(t, err)
			assert.Contains(t, err.Error(), tc.expectedError.Error())
		})
	}
}

func TestInvoice_RevertAdvancePayment(t *testing.T) {
	date := time.Date(2023, 10, 11, 0, 0, 0, 0, time.UTC)
	otherInvoiceID := uuid.MustParse("12121212-1212-1212-1212-121212121212")

	tests := map[string]struct {
		invoice       domain.Invoice
		movement      domain.Movement
		movementErr   error
		expectRevert  bool
		expectedError error
	}{
		"should revert advance payment returning money and consuming limit": {
			invoice:      fixture.InvoiceMock(),
			movement:     advanceMovement(-15000, date),
			expectRevert: true,
		},
		"should reject paid invoice": {
			invoice:       fixture.InvoiceMock(fixture.WithInvoiceIsPaid(true)),
			movement:      advanceMovement(-15000, date),
			expectedError: ErrAdvanceInvoiceAlreadyPaid,
		},
		"should return not found when movement does not exist": {
			invoice:       fixture.InvoiceMock(),
			movementErr:   repository.ErrMovementNotFound,
			expectedError: ErrAdvancePaymentNotFound,
		},
		"should return not found when movement is not an advance payment": {
			invoice: fixture.InvoiceMock(),
			movement: fixture.MovementMock(
				fixture.WithMovementID(advanceMovementID),
				fixture.WithMovementType(domain.TypePaymentInvoicePayment),
				fixture.WithMovementInvoiceID(&fixture.InvoiceID),
			),
			expectedError: ErrAdvancePaymentNotFound,
		},
		"should return not found when advance payment belongs to another invoice": {
			invoice: fixture.InvoiceMock(),
			movement: fixture.MovementMock(
				fixture.WithMovementID(advanceMovementID),
				fixture.WithMovementType(domain.TypePaymentInvoiceAdvancePayment),
				fixture.WithMovementInvoiceID(&otherInvoiceID),
			),
			expectedError: ErrAdvancePaymentNotFound,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			invoiceRepo := &MockInvoiceRepository{}
			creditCardRepo := &MockCreditCardRepository{}
			walletRepo := &MockWalletRepository{}
			txManager := &MockTransactionManager{}
			movementRepo := &MockMovementRepository{}

			invoiceRepo.On("FindByID", fixture.InvoiceID).Return(tc.invoice, nil)
			invoiceRepo.On("FindByIDForUpdate", mock.Anything, fixture.InvoiceID).Return(tc.invoice, nil).Maybe()
			movementRepo.On("FindByID", advanceMovementID).Return(tc.movement, tc.movementErr).Maybe()
			movementRepo.On("FindByIDForUpdate", mock.Anything, advanceMovementID).Return(tc.movement, tc.movementErr).Maybe()
			movementRepo.On("FindAdvancePaymentsByInvoiceIDs", mock.Anything).Return(domain.MovementList{}, nil).Maybe()

			if tc.expectRevert {
				walletRepo.On("FindByID", &fixture.DefaultWalletID).Return(fixture.WalletMock(fixture.WithWalletBalance(100000)), nil)
				walletRepo.On("AddBalance", mock.Anything, &fixture.DefaultWalletID, money.Cents(15000)).Return(nil)
				movementRepo.On("Delete", mock.Anything, advanceMovementID).Return(nil)
				creditCardRepo.On("UpdateLimitDelta", mock.Anything, fixture.CreditCardID, money.Cents(-15000)).Return(domain.CreditCard{}, nil)
				txManager.On("WithTransaction", mock.Anything).Return(nil)
			}

			useCase := NewInvoice(invoiceRepo, creditCardRepo, walletRepo, movementRepo, txManager)

			result, err := useCase.RevertAdvancePayment(context.Background(), fixture.InvoiceID, advanceMovementID)

			if tc.expectedError != nil {
				assert.ErrorIs(t, err, tc.expectedError)
				movementRepo.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, money.Cents(0), result.AdvancePaidAmount)
			assert.Equal(t, money.Cents(-150000), result.RemainingAmount)
			walletRepo.AssertExpectations(t)
			movementRepo.AssertExpectations(t)
			creditCardRepo.AssertExpectations(t)
		})
	}
}

func TestInvoice_FindByID_AdvanceDerivedFields(t *testing.T) {
	date := time.Date(2023, 10, 11, 0, 0, 0, 0, time.UTC)

	tests := map[string]struct {
		invoice           domain.Invoice
		advances          domain.MovementList
		expectedAdvance   money.Cents
		expectedRemaining money.Cents
		expectedCount     int
	}{
		"should expose zero advance when there is none": {
			invoice:           fixture.InvoiceMock(),
			advances:          domain.MovementList{},
			expectedAdvance:   0,
			expectedRemaining: -150000,
		},
		"should derive advance and remaining from advance payments": {
			invoice: fixture.InvoiceMock(fixture.WithInvoiceAmount(-150390)),
			advances: domain.MovementList{
				advanceMovement(-15000, date),
				advanceMovement(-4900, date.AddDate(0, 0, 5)),
			},
			expectedAdvance:   -19900,
			expectedRemaining: -130490,
			expectedCount:     2,
		},
		"should keep remaining as the covered value after the invoice is paid": {
			invoice:           fixture.InvoiceMock(fixture.WithInvoiceAmount(-150390), fixture.WithInvoiceIsPaid(true)),
			advances:          domain.MovementList{advanceMovement(-19900, date)},
			expectedAdvance:   -19900,
			expectedRemaining: -130490,
			expectedCount:     1,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			invoiceRepo := &MockInvoiceRepository{}
			movementRepo := &MockMovementRepository{}
			invoiceRepo.On("FindByID", fixture.InvoiceID).Return(tc.invoice, nil)
			movementRepo.On("FindAdvancePaymentsByInvoiceIDs", []uuid.UUID{fixture.InvoiceID}).Return(tc.advances, nil)
			useCase := NewInvoice(invoiceRepo, &MockCreditCardRepository{}, &MockWalletRepository{}, movementRepo, &MockTransactionManager{})

			result, err := useCase.FindByID(context.Background(), fixture.InvoiceID)

			assert.NoError(t, err)
			assert.Equal(t, tc.invoice.Amount, result.Amount)
			assert.Equal(t, tc.expectedAdvance, result.AdvancePaidAmount)
			assert.Equal(t, tc.expectedRemaining, result.RemainingAmount)
			assert.Len(t, result.AdvancePayments, tc.expectedCount)
		})
	}
}

func TestInvoice_Pay_OperatesOnRemainingAmount(t *testing.T) {
	date := time.Date(2023, 10, 11, 0, 0, 0, 0, time.UTC)
	payDate := time.Date(2023, 10, 22, 0, 0, 0, 0, time.UTC)

	tests := map[string]struct {
		invoiceAmount  money.Cents
		advances       domain.MovementList
		amount         *money.Cents
		expectedPaid   money.Cents
		expectedRemain money.Cents // sobra lançada na fatura seguinte (0 = nenhuma)
		expectedError  error
	}{
		"should pay the remaining amount by default without leftover (Mercado Pago case)": {
			invoiceAmount: -150390,
			advances:      domain.MovementList{advanceMovement(-15000, date), advanceMovement(-4900, date)},
			expectedPaid:  -130490,
		},
		"should send to next invoice only what is left of the remaining amount": {
			invoiceAmount:  -150000,
			advances:       domain.MovementList{advanceMovement(-50000, date)},
			amount:         ptr(money.Cents(-60000)),
			expectedPaid:   -60000,
			expectedRemain: -40000,
		},
		"should reject amount greater than the remaining amount": {
			invoiceAmount: -150000,
			advances:      domain.MovementList{advanceMovement(-50000, date)},
			amount:        ptr(money.Cents(-120000)),
			expectedError: ErrInvalidPaymentAmount,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			invoiceRepo := &MockInvoiceRepository{}
			creditCardRepo := &MockCreditCardRepository{}
			walletRepo := &MockWalletRepository{}
			txManager := &MockTransactionManager{}
			movementRepo := &MockMovementRepository{}

			invoice := fixture.InvoiceMock(fixture.WithInvoiceAmount(tc.invoiceAmount))
			invoiceRepo.On("FindByID", fixture.InvoiceID).Return(invoice, nil)
			invoiceRepo.On("FindByIDForUpdate", mock.Anything, fixture.InvoiceID).Return(invoice, nil).Maybe()
			movementRepo.On("FindAdvancePaymentsByInvoiceIDs", mock.Anything).Return(tc.advances, nil)
			walletRepo.On("FindByID", &fixture.DefaultWalletID).Return(fixture.WalletMock(fixture.WithWalletBalance(500000)), nil)

			if tc.expectedError == nil {
				paid := fixture.InvoiceMock(fixture.WithInvoiceAmount(tc.invoiceAmount), fixture.WithInvoicePayment(payDate, fixture.DefaultWalletID))
				walletRepo.On("AddBalance", mock.Anything, &fixture.DefaultWalletID, tc.expectedPaid).Return(nil)
				invoiceRepo.On("UpdateStatus", mock.Anything, mock.Anything, fixture.InvoiceID, true, mock.Anything, &fixture.DefaultWalletID).Return(paid, nil)
				movementRepo.On("Add", mock.Anything, mock.MatchedBy(func(m domain.Movement) bool {
					return m.TypePayment == domain.TypePaymentInvoicePayment && m.Amount == tc.expectedPaid
				})).Return(domain.Movement{}, nil)
				creditCardRepo.On("UpdateLimitDelta", mock.Anything, fixture.CreditCardID, -tc.expectedPaid).Return(domain.CreditCard{}, nil)
				movementRepo.On("PayByInvoiceID", mock.Anything, fixture.InvoiceID).Return(nil)

				if tc.expectedRemain != 0 {
					next := fixture.InvoiceMock(fixture.WithInvoiceAmount(0))
					invoiceRepo.On("FindByMonthAndCreditCard", mock.Anything, fixture.CreditCardID).Return(next, nil)
					invoiceRepo.On("AddAmount", mock.Anything, *next.ID, tc.expectedRemain).Return(next, nil)
					movementRepo.On("Add", mock.Anything, mock.MatchedBy(func(m domain.Movement) bool {
						return m.TypePayment == domain.TypePaymentInvoiceRemainder && m.Amount == tc.expectedRemain
					})).Return(domain.Movement{}, nil)
				}
			}

			txManager.On("WithTransaction", mock.Anything).Return(nil).Maybe()
			invoiceRepo.On("FindByMonthAndCreditCard", mock.Anything, fixture.CreditCardID).
				Return(domain.Invoice{}, repository.ErrInvoiceNotFound).Maybe()

			useCase := NewInvoice(invoiceRepo, creditCardRepo, walletRepo, movementRepo, txManager)

			_, err := useCase.Pay(context.Background(), fixture.InvoiceID, fixture.DefaultWalletID, &payDate, tc.amount)

			if tc.expectedError != nil {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectedError.Error())
				return
			}
			assert.NoError(t, err)
			movementRepo.AssertExpectations(t)
			invoiceRepo.AssertExpectations(t)
			if tc.expectedRemain == 0 {
				movementRepo.AssertNotCalled(t, "Add", mock.Anything, mock.MatchedBy(func(m domain.Movement) bool {
					return m.TypePayment == domain.TypePaymentInvoiceRemainder
				}))
			}
		})
	}
}

func TestInvoice_RevertPayment_KeepsAdvancePayments(t *testing.T) {
	date := time.Date(2023, 10, 11, 0, 0, 0, 0, time.UTC)

	invoiceRepo := &MockInvoiceRepository{}
	creditCardRepo := &MockCreditCardRepository{}
	walletRepo := &MockWalletRepository{}
	txManager := &MockTransactionManager{}
	movementRepo := &MockMovementRepository{}

	paymentDate := time.Date(2023, 10, 22, 0, 0, 0, 0, time.UTC)
	invoice := fixture.InvoiceMock(fixture.WithInvoicePayment(paymentDate, fixture.WalletID))
	invoiceRepo.On("FindByID", fixture.InvoiceID).Return(invoice, nil)
	invoiceRepo.On("FindByIDForUpdate", mock.Anything, fixture.InvoiceID).Return(invoice, nil).Maybe()
	invoiceRepo.On("UpdateStatus", mock.Anything, mock.Anything, fixture.InvoiceID, false, (*time.Time)(nil), (*uuid.UUID)(nil)).Return(invoice, nil)
	movementRepo.On("FindInvoicePaymentByInvoiceID", fixture.InvoiceID).Return(fixture.MovementMock(
		fixture.WithMovementAmount(-100000), fixture.WithMovementType(domain.TypePaymentInvoicePayment)), nil)
	movementRepo.On("FindAdvancePaymentsByInvoiceIDs", mock.Anything).Return(domain.MovementList{advanceMovement(-50000, date)}, nil)
	walletRepo.On("FindByID", &fixture.WalletID).Return(fixture.WalletMock(fixture.WithWalletBalance(200000)), nil)
	walletRepo.On("AddBalance", mock.Anything, &fixture.WalletID, money.Cents(100000)).Return(nil)
	movementRepo.On("DeleteByInvoiceID", mock.Anything, fixture.InvoiceID).Return(nil)
	creditCardRepo.On("UpdateLimitDelta", mock.Anything, fixture.CreditCardID, money.Cents(-100000)).Return(domain.CreditCard{}, nil)
	movementRepo.On("RevertPayByInvoiceID", mock.Anything, fixture.InvoiceID).Return(nil)
	txManager.On("WithTransaction", mock.Anything).Return(nil)
	invoiceRepo.On("FindByMonthAndCreditCard", mock.Anything, fixture.CreditCardID).
		Return(domain.Invoice{}, repository.ErrInvoiceNotFound)

	useCase := NewInvoice(invoiceRepo, creditCardRepo, walletRepo, movementRepo, txManager)

	result, err := useCase.RevertPayment(context.Background(), fixture.InvoiceID)

	assert.NoError(t, err)
	assert.Equal(t, money.Cents(-50000), result.AdvancePaidAmount)
	assert.Equal(t, money.Cents(-100000), result.RemainingAmount)
	movementRepo.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
	movementRepo.AssertExpectations(t)
	creditCardRepo.AssertExpectations(t)
}

func ptr[T any](v T) *T { return &v }
