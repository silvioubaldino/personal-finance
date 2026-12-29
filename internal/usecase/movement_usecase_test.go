package usecase

import (
	"context"
	"errors"
	"fmt"
	"personal-finance/internal/domain/money"
	"testing"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/domain/fixture"
	"personal-finance/internal/infrastructure/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"gorm.io/gorm"
)

func TestMovement_Add(t *testing.T) {
	tests := map[string]struct {
		movementInput    domain.Movement
		mockSetup        func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager, mockInvoiceUseCase *MockInvoice, mockCreditCardRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository)
		expectedMovement domain.Movement
		expectedError    error
	}{
		"should add regular movement with success": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Compra no supermercado"),
				fixture.AsMovementExpense(5000),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager, mockInvoiceUseCase *MockInvoice, mockCreditCardRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository) {
				movement := fixture.MovementMock(
					fixture.WithMovementDescription("Compra no supermercado"),
					fixture.AsMovementExpense(5000),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)

				mockMovRepo.On("Add", mock.Anything, movement).Return(movement, nil)

				mockWalletRepo.On("FindByID", movement.WalletID).Return(domain.Wallet{
					ID:      movement.WalletID,
					Balance: 100000,
				}, nil)

				updatedWallet := domain.Wallet{
					ID:      movement.WalletID,
					Balance: 95000,
				}
				mockWalletRepo.On("AddBalance", mock.Anything, updatedWallet.ID, updatedWallet.Balance-100000).Return(nil)
			},
			expectedMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Compra no supermercado"),
				fixture.AsMovementExpense(5000),
			),
			expectedError: nil,
		},
		"should add unpaid movement with success": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Compra parcelada"),
				fixture.AsMovementExpense(20000),
				fixture.AsMovementUnpaid(),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager, mockInvoiceUseCase *MockInvoice, mockCreditCardRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository) {
				movement := fixture.MovementMock(
					fixture.WithMovementDescription("Compra parcelada"),
					fixture.AsMovementExpense(20000),
					fixture.AsMovementUnpaid(),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)

				mockMovRepo.On("Add", mock.Anything, movement).Return(movement, nil)
			},
			expectedMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Compra parcelada"),
				fixture.AsMovementExpense(20000),
				fixture.AsMovementUnpaid(),
			),
			expectedError: nil,
		},
		"should add recurrent movement with success": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Assinatura mensal"),
				fixture.AsMovementExpense(3000),
				fixture.AsMovementRecurrent(),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager, mockInvoiceUseCase *MockInvoice, mockCreditCardRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository) {
				movementWithoutRecurrentID := fixture.MovementMock(
					fixture.WithMovementDescription("Assinatura mensal"),
					fixture.AsMovementExpense(3000),
					fixture.AsMovementRecurrent(),
				)

				movementWithRecurrentID := fixture.MovementMock(
					fixture.WithMovementDescription("Assinatura mensal"),
					fixture.AsMovementExpense(3000),
					fixture.AsMovementRecurrent(),
					fixture.WithMovementRecurrentID(),
				)

				recurrent := domain.ToRecurrentMovement(movementWithoutRecurrentID)
				createdRecurrent := recurrent
				createdRecurrent.ID = &fixture.RecurrentID

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)

				mockRecRepo.On("Add", mock.Anything, recurrent).Return(createdRecurrent, nil)
				mockMovRepo.On("Add", mock.Anything, movementWithRecurrentID).Return(movementWithRecurrentID, nil)

				mockWalletRepo.On("FindByID", movementWithoutRecurrentID.WalletID).Return(domain.Wallet{
					ID:      movementWithoutRecurrentID.WalletID,
					Balance: 100000,
				}, nil)

				updatedWallet := domain.Wallet{
					ID:      movementWithoutRecurrentID.WalletID,
					Balance: 97000,
				}
				mockWalletRepo.On("AddBalance", mock.Anything, updatedWallet.ID, updatedWallet.Balance-100000).Return(nil)
			},
			expectedMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Assinatura mensal"),
				fixture.AsMovementExpense(3000),
				fixture.AsMovementRecurrent(),
				fixture.WithMovementRecurrentID(),
			),
			expectedError: nil,
		},
		"should return error when subcategory does not belong to category": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento com subcategoria inválida"),
				fixture.WithMovementSubCategoryID(fixture.SubCategoryID),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager, mockInvoiceUseCase *MockInvoice, mockCreditCardRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository) {
				movement := fixture.MovementMock(
					fixture.WithMovementDescription("Movimento com subcategoria inválida"),
					fixture.WithMovementSubCategoryID(fixture.SubCategoryID),
				)

				mockSubCat.On("IsSubCategoryBelongsToCategory", fixture.SubCategoryID, *movement.CategoryID).Return(false, nil)
			},
			expectedMovement: domain.Movement{},
			expectedError: fmt.Errorf("validate subcategory: %w: %s",
				fmt.Errorf("invalid input"),
				"subcategory does not belong to the provided category",
			),
		},
		"should return error when fails to add movement": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento com erro"),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager, mockInvoiceUseCase *MockInvoice, mockCreditCardRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository) {
				movement := fixture.MovementMock(
					fixture.WithMovementDescription("Movimento com erro"),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(errors.New("error when creating movement"))

				mockMovRepo.On("Add", mock.Anything, movement).Return(domain.Movement{}, errors.New("error when creating movement"))
			},
			expectedMovement: domain.Movement{},
			expectedError:    errors.New("error when creating movement"),
		},
		"should return error when fails to find wallet": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento com erro na carteira"),
				fixture.AsMovementExpense(10000),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager, mockInvoiceUseCase *MockInvoice, mockCreditCardRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository) {
				movement := fixture.MovementMock(
					fixture.WithMovementDescription("Movimento com erro na carteira"),
					fixture.AsMovementExpense(10000),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(errors.New("error when searching wallet"))

				mockMovRepo.On("Add", mock.Anything, movement).Return(movement, nil)

				mockWalletRepo.On("FindByID", movement.WalletID).Return(domain.Wallet{}, errors.New("error when searching wallet"))
			},
			expectedMovement: domain.Movement{},
			expectedError:    errors.New("error when searching wallet"),
		},
		"should return error when fails to update wallet balance": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento com erro na atualização da carteira"),
				fixture.AsMovementExpense(15000),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager, mockInvoiceUseCase *MockInvoice, mockCreditCardRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository) {
				movement := fixture.MovementMock(
					fixture.WithMovementDescription("Movimento com erro na atualização da carteira"),
					fixture.AsMovementExpense(15000),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(errors.New("error when updating wallet"))

				mockMovRepo.On("Add", mock.Anything, movement).Return(movement, nil)

				mockWalletRepo.On("FindByID", movement.WalletID).Return(domain.Wallet{
					ID:      movement.WalletID,
					Balance: 100000,
				}, nil)

				updatedWallet := domain.Wallet{
					ID:      movement.WalletID,
					Balance: 85000,
				}
				mockWalletRepo.On("AddBalance", mock.Anything, updatedWallet.ID, updatedWallet.Balance-100000).Return(errors.New("error when updating wallet"))
			},
			expectedMovement: domain.Movement{},
			expectedError:    errors.New("error when updating wallet"),
		},
		"should return error when fails to create recurrence": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento recorrente com erro"),
				fixture.AsMovementExpense(20000),
				fixture.AsMovementRecurrent(),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager, mockInvoiceUseCase *MockInvoice, mockCreditCardRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository) {
				movement := fixture.MovementMock(
					fixture.WithMovementDescription("Movimento recorrente com erro"),
					fixture.AsMovementExpense(20000),
					fixture.AsMovementRecurrent(),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(errors.New("error when creating recurrence"))

				recurrent := domain.ToRecurrentMovement(movement)

				mockRecRepo.On("Add", mock.Anything, recurrent).Return(domain.RecurrentMovement{}, errors.New("error when creating recurrence"))
			},
			expectedMovement: domain.Movement{},
			expectedError:    errors.New("error when creating recurrence"),
		},
		"should add credit card movement with success": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Compra no cartão de crédito"),
				fixture.AsMovementExpense(15000),
				fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
				fixture.WithMovementCreditCardID(&fixture.CreditCardID),
				fixture.WithMovementDate(time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC)),
			),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceUseCase *MockInvoice,
				mockCreditCardRepo *MockCreditCardRepository,
				mockInvoiceRepo *MockInvoiceRepository) {
				testDate := time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC)
				movement := fixture.MovementMock(
					fixture.WithMovementDescription("Compra no cartão de crédito"),
					fixture.AsMovementExpense(15000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementDate(testDate),
					fixture.WithMovementIsPaid(false),
				)

				invoice := fixture.InvoiceMock(
					fixture.WithInvoiceAmount(15000),
					fixture.WithInvoiceIsPaid(false),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)

				creditCard := fixture.CreditCardMock()
				mockCreditCardRepo.On("FindByID", fixture.CreditCardID).Return(creditCard, nil)

				mockInvoiceUseCase.On("FindOrCreateInvoiceForMovement", mock.Anything, mock.Anything, &fixture.CreditCardID, mock.Anything).Return(invoice, nil)
				updatedInvoice := invoice
				mockInvoiceRepo.On("AddAmount", mock.Anything, *invoice.ID, movement.Amount).Return(updatedInvoice, nil)

				mockCreditCardRepo.On("UpdateLimitDelta", mock.Anything, fixture.CreditCardID, movement.Amount).Return(creditCard, nil)

				movementWithInvoice := movement
				movementWithInvoice.CreditCardInfo.InvoiceID = invoice.ID

				mockMovRepo.On("Add", mock.Anything, movementWithInvoice).Return(movementWithInvoice, nil)
			},
			expectedMovement: func() domain.Movement {
				testDate := time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC)
				movement := fixture.MovementMock(
					fixture.WithMovementDescription("Compra no cartão de crédito"),
					fixture.AsMovementExpense(15000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementDate(testDate),
					fixture.WithMovementIsPaid(false),
				)
				movement.CreditCardInfo.InvoiceID = &fixture.InvoiceID
				return movement
			}(),
			expectedError: nil,
		},
		"should fail to add credit card movement when credit card is empty": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Compra no cartão de crédito"),
				fixture.AsMovementExpense(15000),
				fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
				fixture.WithMovementCreditCardID(nil),
				fixture.WithMovementDate(time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC)),
			),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceUseCase *MockInvoice,
				mockCreditCardRepo *MockCreditCardRepository,
				mockInvoiceRepo *MockInvoiceRepository) {

				mockInvoiceUseCase.On("FindOrCreateInvoiceForMovement", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(domain.Invoice{}, errors.New("invalid credit card ID"))

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(errors.New("error finding/creating invoice: invalid credit card ID"))
			},
			expectedMovement: domain.Movement{},
			expectedError:    errors.New("error finding/creating invoice: invalid credit card ID"),
		},
		"should fail to add credit card movement when FindOrCreateInvoiceForMovement fails": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Compra no cartão de crédito"),
				fixture.AsMovementExpense(15000),
				fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
				fixture.WithMovementCreditCardID(&fixture.CreditCardID),
				fixture.WithMovementDate(time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC)),
			),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceUseCase *MockInvoice,
				mockCreditCardRepo *MockCreditCardRepository,
				mockInvoiceRepo *MockInvoiceRepository) {

				creditCard := fixture.CreditCardMock()
				mockCreditCardRepo.On("FindByID", fixture.CreditCardID).Return(creditCard, nil)

				mockInvoiceUseCase.On("FindOrCreateInvoiceForMovement", mock.Anything, mock.Anything, &fixture.CreditCardID, mock.Anything).
					Return(domain.Invoice{}, errors.New("database connection failed"))

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(errors.New("error finding/creating invoice: database connection failed"))
			},
			expectedMovement: domain.Movement{},
			expectedError:    errors.New("error finding/creating invoice: database connection failed"),
		},
		"should fail to add credit card movement when invoiceRepo.AddAmount fails": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Compra no cartão de crédito"),
				fixture.AsMovementExpense(15000),
				fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
				fixture.WithMovementCreditCardID(&fixture.CreditCardID),
				fixture.WithMovementDate(time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC)),
			),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceUseCase *MockInvoice,
				mockCreditCardRepo *MockCreditCardRepository,
				mockInvoiceRepo *MockInvoiceRepository) {

				creditCard := fixture.CreditCardMock()
				mockCreditCardRepo.On("FindByID", fixture.CreditCardID).Return(creditCard, nil)

				invoice := fixture.InvoiceMock(
					fixture.WithInvoiceAmount(15000),
					fixture.WithInvoiceIsPaid(false),
				)

				mockInvoiceUseCase.On("FindOrCreateInvoiceForMovement", mock.Anything, mock.Anything, &fixture.CreditCardID, mock.Anything).
					Return(invoice, nil)

				mockMovRepo.On("Add", mock.Anything, mock.Anything).Return(domain.Movement{}, nil)

				mockInvoiceRepo.On("AddAmount", mock.Anything, *invoice.ID, mock.Anything).
					Return(domain.Invoice{}, errors.New("failed to update invoice amount"))

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(errors.New("error updating invoice amount: failed to update invoice amount"))
			},
			expectedMovement: domain.Movement{},
			expectedError:    errors.New("error updating invoice amount: failed to update invoice amount"),
		},
		"should fail to add credit card movement when CreditCardInfo is nil": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Compra no cartão sem informações"),
				fixture.AsMovementExpense(15000),
				fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
				fixture.WithMovementDate(time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC)),
			),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceUseCase *MockInvoice,
				mockCreditCardRepo *MockCreditCardRepository,
				mockInvoiceRepo *MockInvoiceRepository) {

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(&gorm.DB{})
					}).Return(errors.New("credit_card_info is required for credit card movements")).Once()
			},
			expectedMovement: domain.Movement{},
			expectedError:    errors.New("credit_card_info is required for credit card movements"),
		},
		"should fail to add credit card movement when repository Add fails": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Compra no cartão com erro no repositório"),
				fixture.AsMovementExpense(20000),
				fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
				fixture.WithMovementCreditCardID(&fixture.CreditCardID),
				fixture.WithMovementDate(time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC)),
				fixture.WithMovementIsPaid(false),
			),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceUseCase *MockInvoice,
				mockCreditCardRepo *MockCreditCardRepository,
				mockInvoiceRepo *MockInvoiceRepository) {

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(&gorm.DB{})
					}).Return(errors.New("failed to save movement in database")).Once()

				creditCard := fixture.CreditCardMock()
				mockCreditCardRepo.On("FindByID", fixture.CreditCardID).Return(creditCard, nil)

				invoice := fixture.InvoiceMock(
					fixture.WithInvoiceAmount(0.0),
					fixture.WithInvoiceIsPaid(false),
				)

				mockInvoiceUseCase.On("FindOrCreateInvoiceForMovement",
					mock.Anything,
					mock.Anything,
					&fixture.CreditCardID,
					mock.Anything,
				).Return(invoice, nil)

				mockInvoiceRepo.On("AddAmount",
					mock.Anything,
					*invoice.ID,
					mock.Anything,
				).Return(invoice, nil)

				mockCreditCardRepo.On("UpdateLimitDelta", mock.Anything, fixture.CreditCardID, mock.Anything).Return(creditCard, nil)

				mockMovRepo.On("Add", mock.Anything, mock.Anything).Return(
					domain.Movement{},
					errors.New("failed to save movement in database"),
				)
			},
			expectedMovement: domain.Movement{},
			expectedError:    errors.New("failed to save movement in database"),
		},
		"should add credit card installment movement (5 installments) with success": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Compra parcelada em 5x"),
				fixture.WithMovementAmount(-10000),
				fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
				fixture.WithMovementCreditCardID(&fixture.CreditCardID),
				fixture.WithMovementInstallment(1, 5),
				fixture.WithMovementDate(time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC)),
				fixture.WithMovementIsPaid(false),
			),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceUseCase *MockInvoice,
				mockCreditCardRepo *MockCreditCardRepository,
				mockInvoiceRepo *MockInvoiceRepository) {

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(&gorm.DB{})
					}).Return(nil).Once()

				creditCard := fixture.CreditCardMock()
				mockCreditCardRepo.On("FindByID", fixture.CreditCardID).Return(creditCard, nil)

				baseInvoice := fixture.InvoiceMock(
					fixture.WithInvoiceAmount(0.0),
					fixture.WithInvoiceIsPaid(false),
				)

				baseDate := time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC)
				installmentAmount := money.Cents(-10000) // -500/5 = -100 per installment

				totalAmount := installmentAmount * 5
				mockInvoiceRepo.On("AddAmount", mock.Anything, *baseInvoice.ID, totalAmount).Return(baseInvoice, nil)
				mockCreditCardRepo.On("UpdateLimitDelta", mock.Anything, fixture.CreditCardID, totalAmount).Return(creditCard, nil)

				for i := 1; i <= 5; i++ {
					installmentDate := baseDate.AddDate(0, i-1, 0)

					mockInvoiceUseCase.On("FindOrCreateInvoiceForMovement",
						mock.Anything,
						mock.Anything,
						&fixture.CreditCardID,
						installmentDate,
					).Return(baseInvoice, nil)

					expectedMovement := fixture.MovementMock(
						fixture.WithMovementDescription("Compra parcelada em 5x"),
						fixture.WithMovementAmount(installmentAmount),
						fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
						fixture.WithMovementCreditCardID(&fixture.CreditCardID),
						fixture.WithMovementInstallment(i, 5),
						fixture.WithMovementDate(installmentDate),
						fixture.WithMovementIsPaid(false),
					)
					expectedMovement.CreditCardInfo.InvoiceID = baseInvoice.ID

					mockMovRepo.On("Add", mock.Anything, mock.Anything).Return(expectedMovement, nil)
				}
			},
			expectedMovement: func() domain.Movement {
				testDate := time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC)
				movement := fixture.MovementMock(
					fixture.WithMovementDescription("Compra parcelada em 5x"),
					fixture.WithMovementAmount(-10000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementInstallment(1, 5),
					fixture.WithMovementDate(testDate),
					fixture.WithMovementIsPaid(false),
				)
				movement.CreditCardInfo.InvoiceID = &fixture.InvoiceID
				return movement
			}(),
			expectedError: nil,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			mockMovRepo := new(MockMovementRepository)
			mockRecRepo := new(MockRecurrentRepository)
			mockWalletRepo := new(MockWalletRepository)
			mockSubCat := new(MockSubCategory)
			mockTxManager := new(MockTransactionManager)
			mockInvoiceRepo := &MockInvoiceRepository{}
			mockInvoiceUseCase := &MockInvoice{}
			mockCreditCardRepo := &MockCreditCardRepository{}

			if tt.mockSetup != nil {
				tt.mockSetup(mockMovRepo, mockRecRepo, mockWalletRepo, mockSubCat, mockTxManager, mockInvoiceUseCase, mockCreditCardRepo, mockInvoiceRepo)
			}

			usecase := NewMovement(
				mockMovRepo,
				mockRecRepo,
				mockWalletRepo,
				mockSubCat,
				mockInvoiceRepo,
				mockInvoiceUseCase,
				mockCreditCardRepo,
				mockTxManager,
				nil,
			)

			result, err := usecase.Add(context.Background(), tt.movementInput)

			assert.Equal(t, tt.expectedError, err)
			assert.Equal(t, tt.expectedMovement, result)

			mockMovRepo.AssertExpectations(t)
			mockRecRepo.AssertExpectations(t)
			mockWalletRepo.AssertExpectations(t)
			mockSubCat.AssertExpectations(t)
			mockTxManager.AssertExpectations(t)
		})
	}
}

func TestMovement_Add_CreditCard_InsufficientLimit(t *testing.T) {
	tests := map[string]struct {
		movementInput domain.Movement
		mockSetup     func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager, mockInvoiceUseCase *MockInvoice, mockCreditCardRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository)
		expectedError error
	}{
		"should fail when credit limit is insufficient for single movement": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Compra acima do limite"),
				fixture.AsMovementExpense(600000),
				fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
				fixture.WithMovementCreditCardID(&fixture.CreditCardID),
				fixture.WithMovementDate(time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC)),
			),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceUseCase *MockInvoice,
				mockCreditCardRepo *MockCreditCardRepository,
				mockInvoiceRepo *MockInvoiceRepository) {

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(domain.ErrCreditLimitInsufficient)

				creditCard := fixture.CreditCardMock(
					fixture.WithCreditCardLimit(500000),
				)
				mockCreditCardRepo.On("FindByID", fixture.CreditCardID).Return(creditCard, nil)
			},
			expectedError: domain.ErrCreditLimitInsufficient,
		},
		"should fail when credit limit is insufficient for installment total": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Compra parcelada acima do limite"),
				fixture.WithMovementAmount(-200000),
				fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
				fixture.WithMovementCreditCardID(&fixture.CreditCardID),
				fixture.WithMovementInstallment(1, 5),
				fixture.WithMovementDate(time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC)),
			),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceUseCase *MockInvoice,
				mockCreditCardRepo *MockCreditCardRepository,
				mockInvoiceRepo *MockInvoiceRepository) {

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(domain.ErrCreditLimitInsufficient)

				creditCard := fixture.CreditCardMock(
					fixture.WithCreditCardLimit(500000),
				)
				mockCreditCardRepo.On("FindByID", fixture.CreditCardID).Return(creditCard, nil)
			},
			expectedError: domain.ErrCreditLimitInsufficient,
		},
		"should succeed when credit limit is exactly sufficient": {
			movementInput: fixture.MovementMock(
				fixture.WithMovementDescription("Compra usando limite exato"),
				fixture.AsMovementExpense(500000),
				fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
				fixture.WithMovementCreditCardID(&fixture.CreditCardID),
				fixture.WithMovementDate(time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC)),
			),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceUseCase *MockInvoice,
				mockCreditCardRepo *MockCreditCardRepository,
				mockInvoiceRepo *MockInvoiceRepository) {

				testDate := time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC)
				movement := fixture.MovementMock(
					fixture.WithMovementDescription("Compra usando limite exato"),
					fixture.AsMovementExpense(500000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementDate(testDate),
					fixture.WithMovementIsPaid(false),
				)

				invoice := fixture.InvoiceMock(
					fixture.WithInvoiceAmount(0.0),
					fixture.WithInvoiceIsPaid(false),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)

				creditCard := fixture.CreditCardMock(
					fixture.WithCreditCardLimit(500000),
				)
				mockCreditCardRepo.On("FindByID", fixture.CreditCardID).Return(creditCard, nil)

				mockInvoiceUseCase.On("FindOrCreateInvoiceForMovement", mock.Anything, mock.Anything, &fixture.CreditCardID, mock.Anything).Return(invoice, nil)
				updatedInvoice := invoice
				mockInvoiceRepo.On("AddAmount", mock.Anything, *invoice.ID, movement.Amount).Return(updatedInvoice, nil)

				mockCreditCardRepo.On("UpdateLimitDelta", mock.Anything, fixture.CreditCardID, movement.Amount).Return(creditCard, nil)

				movementWithInvoice := movement
				movementWithInvoice.CreditCardInfo.InvoiceID = invoice.ID

				mockMovRepo.On("Add", mock.Anything, movementWithInvoice).Return(movementWithInvoice, nil)
			},
			expectedError: nil,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			mockMovRepo := new(MockMovementRepository)
			mockRecRepo := new(MockRecurrentRepository)
			mockWalletRepo := new(MockWalletRepository)
			mockSubCat := new(MockSubCategory)
			mockTxManager := new(MockTransactionManager)
			mockInvoiceRepo := &MockInvoiceRepository{}
			mockInvoiceUseCase := &MockInvoice{}
			mockCreditCardRepo := &MockCreditCardRepository{}

			if tt.mockSetup != nil {
				tt.mockSetup(mockMovRepo, mockRecRepo, mockWalletRepo, mockSubCat, mockTxManager, mockInvoiceUseCase, mockCreditCardRepo, mockInvoiceRepo)
			}

			usecase := NewMovement(
				mockMovRepo,
				mockRecRepo,
				mockWalletRepo,
				mockSubCat,
				mockInvoiceRepo,
				mockInvoiceUseCase,
				mockCreditCardRepo,
				mockTxManager,
				nil,
			)

			_, err := usecase.Add(context.Background(), tt.movementInput)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
			} else {
				assert.NoError(t, err)
			}

			mockCreditCardRepo.AssertExpectations(t)
		})
	}
}

func TestMovement_FindByPeriod(t *testing.T) {
	tests := map[string]struct {
		periodInput        domain.Period
		mockSetup          func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockInvoiceUseCase *MockInvoice)
		expectedPeriodData domain.PeriodData
		expectedError      error
	}{
		"should find only non-recurrent movement with success": {
			periodInput: domain.Period{
				From: time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC),
				To:   time.Date(2025, 5, 31, 23, 59, 59, 0, time.UTC),
			},
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockInvoiceUseCase *MockInvoice) {
				mockMovRepo.On("FindByPeriod", mock.Anything, mock.Anything).Return(domain.MovementList{
					fixture.MovementMock(fixture.WithMovementDescription("Compra no supermercado")),
				}, nil)

				mockRecRepo.On("FindByMonth", mock.Anything, mock.Anything).Return([]domain.RecurrentMovement{}, nil)

				mockInvoiceUseCase.On("FindDetailedInvoicesByPeriod", mock.Anything, mock.Anything).Return([]domain.DetailedInvoice{}, nil)
			},
			expectedPeriodData: domain.PeriodData{
				Movements: domain.MovementList{
					fixture.MovementMock(fixture.WithMovementDescription("Compra no supermercado")),
				},
				Invoices: []domain.DetailedInvoice{},
			},
			expectedError: nil,
		},
		"should find movement with recurrence and ignore recurrent movement": {
			periodInput: domain.Period{
				From: time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC),
				To:   time.Date(2025, 5, 31, 23, 59, 59, 0, time.UTC),
			},
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockInvoiceUseCase *MockInvoice) {
				movement := fixture.MovementMock(
					fixture.WithMovementDescription("Assinatura mensal"),
					fixture.AsMovementRecurrent(),
					fixture.WithMovementRecurrentID(),
				)

				recurrent := fixture.RecurrentMovementMock(
					fixture.WithRecurrentMovementDescription("Assinatura mensal"),
				)

				mockMovRepo.On("FindByPeriod", mock.Anything, mock.Anything).Return(domain.MovementList{movement}, nil)
				mockRecRepo.On("FindByMonth", mock.Anything, mock.Anything).Return([]domain.RecurrentMovement{recurrent}, nil)

				mockInvoiceUseCase.On("FindDetailedInvoicesByPeriod", mock.Anything, mock.Anything).Return([]domain.DetailedInvoice{}, nil)
			},
			expectedPeriodData: domain.PeriodData{
				Movements: []domain.Movement{
					fixture.MovementMock(
						fixture.WithMovementDescription("Assinatura mensal"),
						fixture.AsMovementRecurrent(),
						fixture.WithMovementRecurrentID(),
					),
				},
				Invoices: []domain.DetailedInvoice{},
			},
			expectedError: nil,
		},
		"should find movement and different recurrent movement with success": {
			periodInput: domain.Period{
				From: time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC),
				To:   time.Date(2025, 5, 31, 23, 59, 59, 0, time.UTC),
			},
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockInvoiceUseCase *MockInvoice) {
				movement := fixture.MovementMock(
					fixture.WithMovementDescription("Compra no supermercado"),
				)

				recurrent := fixture.RecurrentMovementMock(
					fixture.WithRecurrentMovementDescription("Assinatura mensal"),
				)

				mockMovRepo.On("FindByPeriod", mock.Anything, mock.Anything).Return(domain.MovementList{movement}, nil)
				mockRecRepo.On("FindByMonth", mock.Anything, mock.Anything).Return([]domain.RecurrentMovement{recurrent}, nil)

				mockInvoiceUseCase.On("FindDetailedInvoicesByPeriod", mock.Anything, mock.Anything).Return([]domain.DetailedInvoice{}, nil)
			},
			expectedPeriodData: func() domain.PeriodData {
				fromRecurrent := domain.FromRecurrentMovement(
					fixture.RecurrentMovementMock(
						fixture.WithRecurrentMovementDescription("Assinatura mensal"),
					),
					time.Date(2025, 5, 31, 23, 59, 59, 0, time.UTC),
				)
				fromRecurrent.ID = &fixture.RecurrentMovementID

				return domain.PeriodData{
					Movements: []domain.Movement{
						fixture.MovementMock(fixture.WithMovementDescription("Compra no supermercado")),
						fromRecurrent,
					},
					Invoices: []domain.DetailedInvoice{},
				}
			}(),
			expectedError: nil,
		},
		"should return error when fails to find movements": {
			periodInput: domain.Period{
				From: time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC),
				To:   time.Date(2025, 5, 31, 23, 59, 59, 0, time.UTC),
			},
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockInvoiceUseCase *MockInvoice) {
				mockMovRepo.On("FindByPeriod", mock.Anything, mock.Anything).
					Return(domain.MovementList{}, errors.New("error to find transactions"))
			},
			expectedPeriodData: domain.PeriodData{},
			expectedError:      errors.New("error to find transactions"),
		},
		"should return error when fails to find recurrent movements": {
			periodInput: domain.Period{
				From: time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC),
				To:   time.Date(2025, 5, 31, 23, 59, 59, 0, time.UTC),
			},
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockInvoiceUseCase *MockInvoice) {
				mockMovRepo.On("FindByPeriod", mock.Anything, mock.Anything).Return(domain.MovementList{
					fixture.MovementMock(fixture.WithMovementDescription("Compra no supermercado")),
				}, nil)

				mockRecRepo.On("FindByMonth", mock.Anything, mock.Anything).Return([]domain.RecurrentMovement{}, errors.New("error to find recurrents"))
			},
			expectedPeriodData: domain.PeriodData{},
			expectedError:      fmt.Errorf("error to find recurrents: %w", errors.New("error to find recurrents")),
		},
		"should return error when fails to find detailed invoices": {
			periodInput: domain.Period{
				From: time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC),
				To:   time.Date(2025, 5, 31, 23, 59, 59, 0, time.UTC),
			},
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockInvoiceUseCase *MockInvoice) {
				mockMovRepo.On("FindByPeriod", mock.Anything, mock.Anything).Return(domain.MovementList{
					fixture.MovementMock(fixture.WithMovementDescription("Compra no supermercado")),
				}, nil)

				mockRecRepo.On("FindByMonth", mock.Anything, mock.Anything).Return([]domain.RecurrentMovement{}, nil)

				mockInvoiceUseCase.On("FindDetailedInvoicesByPeriod", mock.Anything, mock.Anything).Return([]domain.DetailedInvoice{}, errors.New("error to find invoices"))
			},
			expectedPeriodData: domain.PeriodData{},
			expectedError:      fmt.Errorf("error to find detailed invoices: %w", errors.New("error to find invoices")),
		},
		"should return detailed invoices": {
			periodInput: domain.Period{
				From: time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC),
				To:   time.Date(2025, 5, 31, 23, 59, 59, 0, time.UTC),
			},
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockInvoiceUseCase *MockInvoice) {
				mockMovRepo.On("FindByPeriod", mock.Anything, mock.Anything).Return(domain.MovementList{}, nil)
				mockRecRepo.On("FindByMonth", mock.Anything, mock.Anything).Return([]domain.RecurrentMovement{}, nil)

				invoices := []domain.DetailedInvoice{
					{
						Invoice: fixture.InvoiceMock(),
						Movements: domain.MovementList{
							fixture.MovementMock(fixture.WithMovementDescription("Invoice Item")),
						},
					},
				}
				mockInvoiceUseCase.On("FindDetailedInvoicesByPeriod", mock.Anything, mock.Anything).Return(invoices, nil)
			},
			expectedPeriodData: domain.PeriodData{
				Movements: domain.MovementList{},
				Invoices: []domain.DetailedInvoice{
					{
						Invoice: fixture.InvoiceMock(),
						Movements: domain.MovementList{
							fixture.MovementMock(fixture.WithMovementDescription("Invoice Item")),
						},
					},
				},
			},
			expectedError: nil,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			mockMovRepo := new(MockMovementRepository)
			mockRecRepo := new(MockRecurrentRepository)
			mockInvoiceUseCase := new(MockInvoice)
			mockCreditCardRepo := new(MockCreditCardRepository)

			if tt.mockSetup != nil {
				tt.mockSetup(mockMovRepo, mockRecRepo, mockInvoiceUseCase)
			}

			usecase := NewMovement(
				mockMovRepo,
				mockRecRepo,
				new(MockWalletRepository),
				new(MockSubCategory),
				new(MockInvoiceRepository),
				mockInvoiceUseCase,
				mockCreditCardRepo,
				new(MockTransactionManager),
				nil,
			)

			periodData, err := usecase.FindByPeriod(context.Background(), tt.periodInput)

			if tt.expectedError != nil {
				assert.Error(t, err)
				assert.Equal(t, tt.expectedError, err)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.expectedPeriodData, periodData)

			mockMovRepo.AssertExpectations(t)
			mockRecRepo.AssertExpectations(t)
			mockInvoiceUseCase.AssertExpectations(t)
		})
	}
}

func TestMovement_Pay(t *testing.T) {
	id := uuid.New()

	tests := map[string]struct {
		id               uuid.UUID
		date             time.Time
		mockSetup        func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager)
		expectedMovement domain.Movement
		expectedError    error
	}{
		"should pay existing movement": {
			id:   fixture.MovementID,
			date: time.Now(),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				movement := fixture.MovementMock()
				movement.IsPaid = false

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)

				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(movement, nil)
				movementPaid := movement
				movementPaid.IsPaid = true
				mockMovRepo.On("UpdateIsPaid", mock.Anything, fixture.MovementID, movementPaid).Return(movementPaid, nil)
				mockWalletRepo.On("FindByID", movement.WalletID).Return(domain.Wallet{ID: movement.WalletID, Balance: 100000}, nil)
				mockWalletRepo.On("AddBalance", mock.Anything, movement.WalletID, movement.Amount).Return(nil)
			},
			expectedMovement: func() domain.Movement {
				m := fixture.MovementMock()
				m.IsPaid = true
				return m
			}(),
			expectedError: nil,
		},
		"should pay recurrent movement": {
			id:   fixture.RecurrentMovementID,
			date: time.Now(),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				recurrent := fixture.RecurrentMovementMock()
				recurrent.Wallet.ID = &id
				recurrent.WalletID = &id
				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.RecurrentMovementID).Return(domain.Movement{}, repository.ErrMovementNotFound)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.RecurrentMovementID).Return(domain.Movement{}, repository.ErrMovementNotFound) /*lock*/
				mockRecRepo.On("FindByID", fixture.RecurrentMovementID).Return(recurrent, nil)
				mov := domain.FromRecurrentMovement(recurrent, time.Now())
				mov.IsPaid = true

				mockMovRepo.On("Add", mock.Anything, mov).Return(mov, nil)
				mockWalletRepo.On("FindByID", mov.WalletID).Return(domain.Wallet{ID: mov.WalletID, Balance: 100000}, nil)
				mockWalletRepo.On("AddBalance", mock.Anything, mov.WalletID, mov.Amount).Return(nil)
			},
			expectedMovement: func() domain.Movement {
				mov := domain.FromRecurrentMovement(fixture.RecurrentMovementMock(), time.Now())
				mov.IsPaid = true
				mov.WalletID = &id
				mov.Wallet.ID = &id
				return mov
			}(),
			expectedError: nil,
		},
		"should return error when wallet has insufficient balance": {
			id:   fixture.RecurrentMovementID,
			date: time.Now(),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				recurrent := fixture.RecurrentMovementMock()
				recurrent.Wallet.ID = &id
				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(fmt.Errorf("error updating wallet: %w", ErrInsufficientBalance))
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.RecurrentMovementID).Return(domain.Movement{}, repository.ErrMovementNotFound)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.RecurrentMovementID).Return(domain.Movement{}, repository.ErrMovementNotFound) /*lock*/
				mockRecRepo.On("FindByID", fixture.RecurrentMovementID).Return(recurrent, nil)
				mov := domain.FromRecurrentMovement(recurrent, time.Now())
				mov.IsPaid = true
				mockMovRepo.On("Add", mock.Anything, mov).Return(mov, nil)
				mockWalletRepo.On("FindByID", mov.WalletID).Return(domain.Wallet{ID: mov.WalletID, Balance: 1000}, nil)
			},
			expectedMovement: domain.Movement{},
			expectedError:    fmt.Errorf("error updating wallet: %w", ErrInsufficientBalance),
		},
		"should return error if date is zero for recurrent": {
			id:   fixture.RecurrentMovementID,
			date: time.Time{},
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(fmt.Errorf("error paying movement with id: %s: %w", fixture.RecurrentMovementID, ErrDateRequired))
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.RecurrentMovementID).Return(domain.Movement{}, repository.ErrMovementNotFound)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.RecurrentMovementID).Return(domain.Movement{}, repository.ErrMovementNotFound) /*lock*/
				mockRecRepo.On("FindByID", fixture.RecurrentMovementID).Return(fixture.RecurrentMovementMock(), nil)
			},
			expectedMovement: domain.Movement{},
			expectedError:    fmt.Errorf("error paying movement with id: %s: %w", fixture.RecurrentMovementID, ErrDateRequired),
		},
		"should return error if already paid": {
			id:   fixture.MovementID,
			date: time.Now(),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				movement := fixture.MovementMock(
					fixture.WithMovementIsPaid(true),
				)
				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(fmt.Errorf("error paying movement with id: %s: %w", fixture.MovementID, ErrMovementAlreadyPaid))
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(movement, nil)
			},
			expectedMovement: domain.Movement{},
			expectedError:    fmt.Errorf("error paying movement with id: %s: %w", fixture.MovementID, ErrMovementAlreadyPaid),
		},
		"should reject paying an internal transfer leg": {
			id:   fixture.MovementID,
			date: time.Now(),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				movement := fixture.MovementMock()
				movement.TypePayment = domain.TypePaymentInternalTransfer

				mockTxManager.On("WithTransaction", mock.Anything).Return(nil)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(movement, nil)
			},
			expectedMovement: domain.Movement{},
			expectedError:    fmt.Errorf("error paying movement with id: %s: %w", fixture.MovementID, ErrTransferMustUsePairEndpoint),
		},
		"should return error when find movement fail": {
			id:   fixture.RecurrentMovementID,
			date: time.Now(),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				recurrent := fixture.RecurrentMovementMock()
				recurrent.Wallet.ID = &id
				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(assert.AnError)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.RecurrentMovementID).Return(domain.Movement{}, assert.AnError)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.RecurrentMovementID).Return(domain.Movement{}, assert.AnError) /*lock*/
			},
			expectedMovement: domain.Movement{},
			expectedError:    assert.AnError,
		},
		"should return error when find recurrent movement fail": {
			id:   fixture.RecurrentMovementID,
			date: time.Now(),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				recurrent := fixture.RecurrentMovementMock()
				recurrent.Wallet.ID = &id
				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(assert.AnError)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.RecurrentMovementID).Return(domain.Movement{}, repository.ErrMovementNotFound)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.RecurrentMovementID).Return(domain.Movement{}, repository.ErrMovementNotFound) /*lock*/
				mockRecRepo.On("FindByID", fixture.RecurrentMovementID).
					Return(domain.RecurrentMovement{}, assert.AnError)
			},
			expectedMovement: domain.Movement{},
			expectedError:    assert.AnError,
		},
		"should return error when add movement fail": {
			id:   fixture.RecurrentMovementID,
			date: time.Now(),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				recurrent := fixture.RecurrentMovementMock()
				recurrent.Wallet.ID = &id
				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(assert.AnError)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.RecurrentMovementID).Return(domain.Movement{}, repository.ErrMovementNotFound)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.RecurrentMovementID).Return(domain.Movement{}, repository.ErrMovementNotFound) /*lock*/
				mockRecRepo.On("FindByID", fixture.RecurrentMovementID).Return(recurrent, nil)
				mov := domain.FromRecurrentMovement(recurrent, time.Now())
				mov.IsPaid = true
				mockMovRepo.On("Add", mock.Anything, mov).Return(domain.Movement{}, assert.AnError)
			},
			expectedMovement: domain.Movement{},
			expectedError:    assert.AnError,
		},
		"should return error when update existing movement fail": {
			id:   fixture.MovementID,
			date: time.Now(),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				movement := fixture.MovementMock()
				movement.IsPaid = false

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(assert.AnError)

				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(movement, nil)
				movementPaid := movement
				movementPaid.IsPaid = true
				mockMovRepo.On("UpdateIsPaid", mock.Anything, fixture.MovementID, movementPaid).
					Return(domain.Movement{}, assert.AnError)
			},
			expectedMovement: domain.Movement{},
			expectedError:    assert.AnError,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			mockMovRepo := new(MockMovementRepository)
			mockRecRepo := new(MockRecurrentRepository)
			mockWalletRepo := new(MockWalletRepository)
			mockTxManager := new(MockTransactionManager)

			if tt.mockSetup != nil {
				tt.mockSetup(mockMovRepo, mockRecRepo, mockWalletRepo, mockTxManager)
			}

			mockInvoiceRepo := &MockInvoiceRepository{}
			usecase := NewMovement(
				mockMovRepo,
				mockRecRepo,
				mockWalletRepo,
				new(MockSubCategory),
				mockInvoiceRepo,
				new(MockInvoice),
				new(MockCreditCardRepository),
				mockTxManager,
				nil,
			)

			result, err := usecase.Pay(context.Background(), tt.id, tt.date)

			assert.Equal(t, tt.expectedError, err)
			assert.Equal(t, tt.expectedMovement, result)

			mockMovRepo.AssertExpectations(t)
			mockRecRepo.AssertExpectations(t)
			mockWalletRepo.AssertExpectations(t)
			mockTxManager.AssertExpectations(t)
		})
	}
}

func TestMovement_RevertPay(t *testing.T) {
	tests := map[string]struct {
		id               uuid.UUID
		mockSetup        func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager)
		expectedMovement domain.Movement
		expectedError    error
	}{
		"should revert pay existing movement": {
			id: fixture.MovementID,
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				movement := fixture.MovementMock(
					fixture.WithMovementIsPaid(true),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)

				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(movement, nil)
				movementUnpaid := movement
				movementUnpaid.IsPaid = false
				mockMovRepo.On("UpdateIsPaid", mock.Anything, fixture.MovementID, movementUnpaid).Return(movementUnpaid, nil)
				mockWalletRepo.On("FindByID", movement.WalletID).Return(domain.Wallet{ID: movement.WalletID, Balance: 100000}, nil)
				mockWalletRepo.On("AddBalance", mock.Anything, movement.WalletID, money.Cents(10000)).Return(nil)
			},
			expectedMovement: func() domain.Movement {
				m := fixture.MovementMock(
					fixture.WithMovementIsPaid(false),
				)
				return m
			}(),
			expectedError: nil,
		},
		"should return error when movement is not paid": {
			id: fixture.MovementID,
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				movement := fixture.MovementMock(
					fixture.WithMovementIsPaid(false),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(fmt.Errorf("error finding movement with id: %s: %w", fixture.MovementID, ErrMovementNotPaid))

				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(movement, nil)
			},
			expectedMovement: domain.Movement{},
			expectedError:    fmt.Errorf("error finding movement with id: %s: %w", fixture.MovementID, ErrMovementNotPaid),
		},
		"should reject reverting an internal transfer leg": {
			id: fixture.MovementID,
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				movement := fixture.MovementMock(
					fixture.WithMovementIsPaid(true),
				)
				movement.TypePayment = domain.TypePaymentInternalTransfer

				mockTxManager.On("WithTransaction", mock.Anything).Return(nil)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(movement, nil)
			},
			expectedMovement: domain.Movement{},
			expectedError:    ErrTransferMustUsePairEndpoint,
		},
		"should return error when movement not found": {
			id: fixture.MovementID,
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(fmt.Errorf("error finding movement with id: %s: %w", fixture.MovementID, repository.ErrMovementNotFound))

				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(domain.Movement{}, repository.ErrMovementNotFound)
			},
			expectedMovement: domain.Movement{},
			expectedError:    fmt.Errorf("error finding movement with id: %s: %w", fixture.MovementID, repository.ErrMovementNotFound),
		},
		"should return error when fails to update movement": {
			id: fixture.MovementID,
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				movement := fixture.MovementMock(
					fixture.WithMovementIsPaid(true),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(fmt.Errorf("error updating movement: %w", assert.AnError))

				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(movement, nil)
				movementUnpaid := movement
				movementUnpaid.IsPaid = false
				mockMovRepo.On("UpdateIsPaid", mock.Anything, fixture.MovementID, movementUnpaid).Return(domain.Movement{}, assert.AnError)
			},
			expectedMovement: domain.Movement{},
			expectedError:    fmt.Errorf("error updating movement: %w", assert.AnError),
		},
		"should return error when fails to update wallet balance": {
			id: fixture.MovementID,
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				movement := fixture.MovementMock(
					fixture.WithMovementIsPaid(true),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(fmt.Errorf("error updating wallet: %w", assert.AnError))

				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(movement, nil)
				movementUnpaid := movement
				movementUnpaid.IsPaid = false
				mockMovRepo.On("UpdateIsPaid", mock.Anything, fixture.MovementID, movementUnpaid).Return(movementUnpaid, nil)
				mockWalletRepo.On("FindByID", movement.WalletID).Return(domain.Wallet{ID: movement.WalletID, Balance: 100000}, nil)
				mockWalletRepo.On("AddBalance", mock.Anything, movement.WalletID, money.Cents(10000)).Return(assert.AnError)
			},
			expectedMovement: domain.Movement{},
			expectedError:    fmt.Errorf("error updating wallet: %w", assert.AnError),
		},
		"should return error when wallet has insufficient balance": {
			id: fixture.MovementID,
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockTxManager *MockTransactionManager) {
				movement := fixture.MovementMock(
					fixture.WithMovementIsPaid(true),
					fixture.AsMovementIncome(500000),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(fmt.Errorf("error updating wallet: %w", ErrInsufficientBalance))

				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(movement, nil)
				movementUnpaid := movement
				movementUnpaid.IsPaid = false
				mockMovRepo.On("UpdateIsPaid", mock.Anything, fixture.MovementID, movementUnpaid).Return(movementUnpaid, nil)
				mockWalletRepo.On("FindByID", movement.WalletID).Return(domain.Wallet{ID: movement.WalletID, Balance: 100000}, nil)
			},
			expectedMovement: domain.Movement{},
			expectedError:    fmt.Errorf("error updating wallet: %w", ErrInsufficientBalance),
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			mockMovRepo := new(MockMovementRepository)
			mockRecRepo := new(MockRecurrentRepository)
			mockWalletRepo := new(MockWalletRepository)
			mockTxManager := new(MockTransactionManager)

			if tt.mockSetup != nil {
				tt.mockSetup(mockMovRepo, mockRecRepo, mockWalletRepo, mockTxManager)
			}

			mockInvoiceRepo := &MockInvoiceRepository{}
			usecase := NewMovement(
				mockMovRepo,
				mockRecRepo,
				mockWalletRepo,
				new(MockSubCategory),
				mockInvoiceRepo,
				new(MockInvoice),
				new(MockCreditCardRepository),
				mockTxManager,
				nil,
			)

			result, err := usecase.RevertPay(context.Background(), tt.id)

			assert.Equal(t, tt.expectedError, err)
			assert.Equal(t, tt.expectedMovement, result)

			mockMovRepo.AssertExpectations(t)
			mockRecRepo.AssertExpectations(t)
			mockWalletRepo.AssertExpectations(t)
			mockTxManager.AssertExpectations(t)
		})
	}
}

func TestMovement_UpdateOne(t *testing.T) {
	tests := map[string]struct {
		id               uuid.UUID
		newMovement      domain.Movement
		mockSetup        func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager)
		expectedMovement domain.Movement
		expectedError    error
	}{
		"should update unpaid movement with success": {
			id: fixture.MovementID,
			newMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento atualizado"),
				fixture.WithMovementAmount(-20000),
				fixture.WithMovementIsPaid(false),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager) {
				existingMovement := fixture.MovementMock(
					fixture.WithMovementDescription("Movimento original"),
					fixture.WithMovementAmount(-10000),
					fixture.WithMovementIsPaid(false),
				)

				updatedMovement := fixture.MovementMock(
					fixture.WithMovementDescription("Movimento atualizado"),
					fixture.WithMovementAmount(-20000),
					fixture.WithMovementIsPaid(false),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(existingMovement, nil)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(existingMovement, nil) /*lock*/
				mockMovRepo.On("Update", mock.Anything, fixture.MovementID, mock.Anything).Return(updatedMovement, nil)
			},
			expectedMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento atualizado"),
				fixture.WithMovementAmount(-20000),
				fixture.WithMovementIsPaid(false),
			),
			expectedError: nil,
		},
		"should update paid movement changing amount with success": {
			id: fixture.MovementID,
			newMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento atualizado"),
				fixture.WithMovementAmount(-20000),
				fixture.WithMovementIsPaid(true),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager) {
				existingMovement := fixture.MovementMock(
					fixture.WithMovementDescription("Movimento original"),
					fixture.WithMovementAmount(-10000),
					fixture.WithMovementIsPaid(true),
				)

				updatedMovement := fixture.MovementMock(
					fixture.WithMovementDescription("Movimento atualizado"),
					fixture.WithMovementAmount(-20000),
					fixture.WithMovementIsPaid(true),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(existingMovement, nil)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(existingMovement, nil) /*lock*/
				mockMovRepo.On("Update", mock.Anything, fixture.MovementID, mock.Anything).Return(updatedMovement, nil)

				mockWalletRepo.On("FindByID", existingMovement.WalletID).Return(domain.Wallet{
					ID:      existingMovement.WalletID,
					Balance: 100000,
				}, nil)
				mockWalletRepo.On("AddBalance", mock.Anything, existingMovement.WalletID, money.Cents(-10000)).Return(nil)
			},
			expectedMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento atualizado"),
				fixture.WithMovementAmount(-20000),
				fixture.WithMovementIsPaid(true),
			),
			expectedError: nil,
		},
		"should update paid movement changing wallet with success": {
			id: fixture.MovementID,
			newMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento transferido"),
				fixture.WithMovementAmount(-10000),
				fixture.WithMovementIsPaid(true),
				fixture.WithMovementWalletID(fixture.FixtureWalletID),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager) {
				existingMovement := fixture.MovementMock(
					fixture.WithMovementDescription("Movimento original"),
					fixture.WithMovementAmount(-10000),
					fixture.WithMovementIsPaid(true),
				)

				updatedMovement := fixture.MovementMock(
					fixture.WithMovementDescription("Movimento transferido"),
					fixture.WithMovementAmount(-10000),
					fixture.WithMovementIsPaid(true),
					fixture.WithMovementWalletID(fixture.FixtureWalletID),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(existingMovement, nil)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(existingMovement, nil) /*lock*/
				mockMovRepo.On("Update", mock.Anything, fixture.MovementID, mock.Anything).Return(updatedMovement, nil)

				mockWalletRepo.On("FindByID", existingMovement.WalletID).Return(domain.Wallet{
					ID:      existingMovement.WalletID,
					Balance: 100000,
				}, nil)
				mockWalletRepo.On("AddBalance", mock.Anything, existingMovement.WalletID, money.Cents(10000)).Return(nil)

				mockWalletRepo.On("FindByID", &fixture.FixtureWalletID).Return(domain.Wallet{
					ID:      &fixture.FixtureWalletID,
					Balance: 100000,
				}, nil)
				mockWalletRepo.On("AddBalance", mock.Anything, &fixture.FixtureWalletID, money.Cents(-10000)).Return(nil)
			},
			expectedMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento transferido"),
				fixture.WithMovementAmount(-10000),
				fixture.WithMovementIsPaid(true),
				fixture.WithMovementWalletID(fixture.FixtureWalletID),
			),
			expectedError: nil,
		},
		"should return error when subcategory does not belong to category": {
			id: fixture.MovementID,
			newMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento com erro"),
				fixture.WithMovementSubCategoryID(fixture.SubCategoryID),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager) {
				newMovement := fixture.MovementMock(
					fixture.WithMovementDescription("Movimento com erro"),
					fixture.WithMovementSubCategoryID(fixture.SubCategoryID),
				)

				mockSubCat.On("IsSubCategoryBelongsToCategory", fixture.SubCategoryID, *newMovement.CategoryID).Return(false, nil)
			},
			expectedMovement: domain.Movement{},
			expectedError: fmt.Errorf("validate subcategory: %w: %s",
				fmt.Errorf("invalid input"),
				"subcategory does not belong to the provided category",
			),
		},
		"should return error when fails to find movement and recurrent": {
			id: fixture.MovementID,
			newMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento com erro"),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager) {
				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(assert.AnError)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(domain.Movement{}, assert.AnError)
			},
			expectedMovement: domain.Movement{},
			expectedError:    assert.AnError,
		},
		"should return error when fails to update movement": {
			id: fixture.MovementID,
			newMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento com erro"),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager) {
				existingMovement := fixture.MovementMock()

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(assert.AnError)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(existingMovement, nil)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(existingMovement, nil) /*lock*/
				mockMovRepo.On("Update", mock.Anything, fixture.MovementID, mock.Anything).Return(domain.Movement{}, assert.AnError)
			},
			expectedMovement: domain.Movement{},
			expectedError:    assert.AnError,
		},
		"should return error when fails to update wallet balance by amount difference": {
			id: fixture.MovementID,
			newMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento com erro"),
				fixture.WithMovementAmount(-20000),
				fixture.WithMovementIsPaid(true),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager) {
				existingMovement := fixture.MovementMock(
					fixture.WithMovementAmount(-10000),
					fixture.WithMovementIsPaid(true),
				)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(existingMovement, nil)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(existingMovement, nil) /*lock*/

				mockWalletRepo.On("FindByID", existingMovement.WalletID).Return(domain.Wallet{
					ID:      existingMovement.WalletID,
					Balance: 1000,
				}, nil)

				mockTxManager.On("WithTransaction", mock.Anything).Return(nil)
			},
			expectedMovement: domain.Movement{},
			expectedError:    ErrInsufficientBalance,
		},
		"should create movement from recurrent when movement not found": {
			id: fixture.MovementID,
			newMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento de recorrente"),
				fixture.WithMovementAmount(-15000),
				fixture.WithMovementIsPaid(false),
				fixture.WithMovementIsRecurrent(true),
				fixture.WithMovementRecurrentID(),
				fixture.WithMovementSubCategoryID(fixture.SubCategoryID),
				fixture.WithMovementDate(time.Date(2023, 9, 15, 10, 0, 0, 0, time.UTC)),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager) {
				createdMovement := fixture.MovementMock(
					fixture.WithMovementDescription("Movimento de recorrente"),
					fixture.WithMovementAmount(-15000),
					fixture.WithMovementIsPaid(false),
				)

				recurrentMovement := fixture.RecurrentMovementMock()

				mockSubCat.On("IsSubCategoryBelongsToCategory", fixture.SubCategoryID, fixture.CategoryID).Return(true, nil)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(domain.Movement{}, repository.ErrMovementNotFound)
				mockRecRepo.On("FindByID", fixture.MovementID).Return(recurrentMovement, nil)
				mockRecRepo.On("FindByID", fixture.RecurrentMovementID).Return(recurrentMovement, nil)
				mockRecRepo.On("Update", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(recurrentMovement, nil)
				mockRecRepo.On("Add", mock.Anything, mock.Anything, mock.Anything).Return(recurrentMovement, nil)
				mockMovRepo.On("Add", mock.Anything, mock.Anything, mock.Anything).Return(createdMovement, nil)
			},
			expectedMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento de recorrente"),
				fixture.WithMovementAmount(-15000),
				fixture.WithMovementIsPaid(false),
			),
			expectedError: nil,
		},
		"should handle recurrent movement and update existing movement": {
			id: fixture.MovementID,
			newMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento recorrente atualizado"),
				fixture.WithMovementAmount(-20000),
				fixture.WithMovementIsRecurrent(true),
				fixture.WithMovementRecurrentID(),
			),
			mockSetup: func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager) {
				existingMovement := fixture.MovementMock(
					fixture.WithMovementDescription("Movimento original"),
					fixture.WithMovementAmount(-10000),
					fixture.WithMovementIsPaid(false),
					fixture.WithMovementIsRecurrent(true),
				)

				updatedMovement := fixture.MovementMock(
					fixture.WithMovementDescription("Movimento recorrente atualizado"),
					fixture.WithMovementAmount(-20000),
					fixture.WithMovementIsRecurrent(true),
				)

				recurrentMovement := fixture.RecurrentMovementMock()

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(existingMovement, nil)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(existingMovement, nil) /*lock*/

				mockRecRepo.On("FindByID", fixture.RecurrentMovementID).Return(recurrentMovement, nil)
				mockRecRepo.On("Update", mock.Anything, &fixture.RecurrentMovementID, mock.Anything).Return(recurrentMovement, nil)
				mockRecRepo.On("Add", mock.Anything, mock.Anything, mock.Anything).Return(recurrentMovement, nil)

				mockMovRepo.On("Update", mock.Anything, fixture.MovementID, mock.Anything).Return(updatedMovement, nil)
			},
			expectedMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Movimento recorrente atualizado"),
				fixture.WithMovementAmount(-20000),
				fixture.WithMovementIsRecurrent(true),
			),
			expectedError: nil,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			mockMovRepo := new(MockMovementRepository)
			mockRecRepo := new(MockRecurrentRepository)
			mockWalletRepo := new(MockWalletRepository)
			mockSubCat := new(MockSubCategory)
			mockTxManager := new(MockTransactionManager)

			if tt.mockSetup != nil {
				tt.mockSetup(mockMovRepo, mockRecRepo, mockWalletRepo, mockSubCat, mockTxManager)
			}

			usecase := NewMovement(
				mockMovRepo,
				mockRecRepo,
				mockWalletRepo,
				mockSubCat,
				new(MockInvoiceRepository),
				new(MockInvoice),
				new(MockCreditCardRepository),
				mockTxManager,
				nil,
			)

			result, err := usecase.UpdateOne(context.Background(), tt.id, tt.newMovement)

			assert.Equal(t, tt.expectedError, err)
			assert.Equal(t, tt.expectedMovement, result)

			mockMovRepo.AssertExpectations(t)
			mockRecRepo.AssertExpectations(t)
			mockWalletRepo.AssertExpectations(t)
			mockSubCat.AssertExpectations(t)
			mockTxManager.AssertExpectations(t)
		})
	}
}

func TestMovement_UpdateOne_CreditCard(t *testing.T) {
	tests := map[string]struct {
		id          uuid.UUID
		newMovement domain.Movement
		mockSetup   func(
			mockMovRepo *MockMovementRepository,
			mockRecRepo *MockRecurrentRepository,
			mockWalletRepo *MockWalletRepository,
			mockSubCat *MockSubCategory,
			mockTxManager *MockTransactionManager,
			mockInvoiceRepo *MockInvoiceRepository,
			mockCreditCardRepo *MockCreditCardRepository,
		)
		expectedMovement domain.Movement
		expectedError    error
	}{
		"should update credit card movement amount and update invoice amount": {
			id: fixture.MovementID,
			newMovement: func() domain.Movement {
				m := fixture.MovementMock(
					fixture.WithMovementDescription("Compra no cartão de crédito atualizada"),
					fixture.AsMovementExpense(15000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementIsPaid(false),
				)
				return m
			}(),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceRepo *MockInvoiceRepository,
				mockCreditCardRepo *MockCreditCardRepository,
			) {
				existing := fixture.MovementMock(
					fixture.WithMovementDescription("Compra no cartão de crédito"),
					fixture.AsMovementExpense(10000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementIsPaid(false),
				)
				existing.CreditCardInfo.InvoiceID = &fixture.InvoiceID

				updated := existing
				updated.Description = "Compra no cartão de crédito atualizada"
				updated.Amount = -15000

				invoice := fixture.InvoiceMock(
					fixture.WithInvoiceAmount(-100000),
					fixture.WithInvoiceIsPaid(false),
				)

				// Transaction wrapper
				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(existing, nil)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(existing, nil) /*lock*/
				mockInvoiceRepo.On("FindByID", *existing.CreditCardInfo.InvoiceID).Return(invoice, nil)
				mockInvoiceRepo.On("FindByIDForUpdate", mock.Anything, *existing.CreditCardInfo.InvoiceID).Return(invoice, nil) /*lock*/

				creditCard := fixture.CreditCardMock()
				mockCreditCardRepo.On("FindByID", fixture.CreditCardID).Return(creditCard, nil)

				// diff = -150 - (-100) = -50 => new invoice amount = -1050
				newAmount := invoice.Amount + (-5000)
				updatedInvoice := invoice
				updatedInvoice.Amount = newAmount
				mockInvoiceRepo.On("AddAmount", mock.Anything, *invoice.ID, money.Cents(-5000)).Return(updatedInvoice, nil)

				mockCreditCardRepo.On("UpdateLimitDelta", mock.Anything, fixture.CreditCardID, money.Cents(-5000)).Return(creditCard, nil)

				mockMovRepo.On("Update", mock.Anything, fixture.MovementID, mock.Anything).Return(updated, nil)
			},
			expectedMovement: func() domain.Movement {
				m := fixture.MovementMock(
					fixture.WithMovementDescription("Compra no cartão de crédito atualizada"),
					fixture.AsMovementExpense(15000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementIsPaid(false),
				)
				m.CreditCardInfo.InvoiceID = &fixture.InvoiceID
				return m
			}(),
			expectedError: nil,
		},
		"should fail when trying to mark credit card movement as paid": {
			id: fixture.MovementID,
			newMovement: func() domain.Movement {
				m := fixture.MovementMock(
					fixture.WithMovementIsPaid(true),
					fixture.AsMovementExpense(15000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
				)
				return m
			}(),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceRepo *MockInvoiceRepository,
				mockCreditCardRepo *MockCreditCardRepository,
			) {
				existing := fixture.MovementMock(
					fixture.WithMovementDescription("Compra no cartão de crédito"),
					fixture.AsMovementExpense(10000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementIsPaid(false),
				)
				existing.CreditCardInfo.InvoiceID = &fixture.InvoiceID

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(ErrCreditMovementShouldNotBePaid)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(existing, nil)
			},
			expectedMovement: domain.Movement{},
			expectedError:    ErrCreditMovementShouldNotBePaid,
		},
		"should fail to update credit movement when invoice is already paid": {
			id: fixture.MovementID,
			newMovement: func() domain.Movement {
				m := fixture.MovementMock(
					fixture.AsMovementExpense(12000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementIsPaid(false),
				)
				return m
			}(),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceRepo *MockInvoiceRepository,
				mockCreditCardRepo *MockCreditCardRepository,
			) {
				existing := fixture.MovementMock(
					fixture.AsMovementExpense(10000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementIsPaid(false),
				)
				existing.CreditCardInfo.InvoiceID = &fixture.InvoiceID

				invoice := fixture.InvoiceMock(
					fixture.WithInvoiceAmount(-100000),
					fixture.WithInvoiceIsPaid(true),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(ErrInvoiceAlreadyPaid)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(existing, nil)
				mockInvoiceRepo.On("FindByID", *existing.CreditCardInfo.InvoiceID).Return(invoice, nil)
			},
			expectedMovement: domain.Movement{},
			expectedError:    ErrInvoiceAlreadyPaid,
		},
		"should fail when invoiceRepo.FindByID returns error": {
			id: fixture.MovementID,
			newMovement: func() domain.Movement {
				m := fixture.MovementMock(
					fixture.AsMovementExpense(12000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementIsPaid(false),
				)
				return m
			}(),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceRepo *MockInvoiceRepository,
				mockCreditCardRepo *MockCreditCardRepository,
			) {
				existing := fixture.MovementMock(
					fixture.AsMovementExpense(10000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementIsPaid(false),
				)
				existing.CreditCardInfo.InvoiceID = &fixture.InvoiceID

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(assert.AnError)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(existing, nil)
				mockInvoiceRepo.On("FindByID", *existing.CreditCardInfo.InvoiceID).Return(domain.Invoice{}, assert.AnError)
			},
			expectedMovement: domain.Movement{},
			expectedError:    assert.AnError,
		},
		"should fail when invoiceRepo.AddAmount returns error": {
			id: fixture.MovementID,
			newMovement: func() domain.Movement {
				m := fixture.MovementMock(
					fixture.AsMovementExpense(15000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementIsPaid(false),
				)
				return m
			}(),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceRepo *MockInvoiceRepository,
				mockCreditCardRepo *MockCreditCardRepository,
			) {
				existing := fixture.MovementMock(
					fixture.AsMovementExpense(10000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementIsPaid(false),
				)
				existing.CreditCardInfo.InvoiceID = &fixture.InvoiceID

				invoice := fixture.InvoiceMock(
					fixture.WithInvoiceAmount(-100000),
					fixture.WithInvoiceIsPaid(false),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(assert.AnError)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(existing, nil)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(existing, nil) /*lock*/
				mockInvoiceRepo.On("FindByID", *existing.CreditCardInfo.InvoiceID).Return(invoice, nil)
				mockInvoiceRepo.On("FindByIDForUpdate", mock.Anything, *existing.CreditCardInfo.InvoiceID).Return(invoice, nil) /*lock*/

				creditCard := fixture.CreditCardMock()
				mockCreditCardRepo.On("FindByID", fixture.CreditCardID).Return(creditCard, nil)

				// diff = -150 - (-100) = -50 => new invoice amount = -1050
				mockInvoiceRepo.On("AddAmount", mock.Anything, *invoice.ID, money.Cents(-5000)).Return(domain.Invoice{}, assert.AnError)

				// Note: UpdateLimitDelta won't be called because AddAmount fails first
			},
			expectedMovement: domain.Movement{},
			expectedError:    assert.AnError,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			mockMovRepo := new(MockMovementRepository)
			mockRecRepo := new(MockRecurrentRepository)
			mockWalletRepo := new(MockWalletRepository)
			mockSubCat := new(MockSubCategory)
			mockTxManager := new(MockTransactionManager)
			mockInvoiceRepo := &MockInvoiceRepository{}
			mockCreditCardRepo := &MockCreditCardRepository{}

			if tt.mockSetup != nil {
				tt.mockSetup(mockMovRepo, mockRecRepo, mockWalletRepo, mockSubCat, mockTxManager, mockInvoiceRepo, mockCreditCardRepo)
			}

			usecase := NewMovement(
				mockMovRepo,
				mockRecRepo,
				mockWalletRepo,
				mockSubCat,
				mockInvoiceRepo,
				new(MockInvoice),
				mockCreditCardRepo,
				mockTxManager,
				nil,
			)

			result, err := usecase.UpdateOne(context.Background(), tt.id, tt.newMovement)

			assert.Equal(t, tt.expectedError, err)
			assert.Equal(t, tt.expectedMovement, result)

			mockMovRepo.AssertExpectations(t)
			mockRecRepo.AssertExpectations(t)
			mockWalletRepo.AssertExpectations(t)
			mockSubCat.AssertExpectations(t)
			mockTxManager.AssertExpectations(t)
			mockInvoiceRepo.AssertExpectations(t)
		})
	}
}

func TestMovement_UpdateOne_CreditCard_InsufficientLimit(t *testing.T) {
	tests := map[string]struct {
		id            uuid.UUID
		newMovement   domain.Movement
		mockSetup     func(mockMovRepo *MockMovementRepository, mockRecRepo *MockRecurrentRepository, mockWalletRepo *MockWalletRepository, mockSubCat *MockSubCategory, mockTxManager *MockTransactionManager, mockInvoiceRepo *MockInvoiceRepository, mockCreditCardRepo *MockCreditCardRepository)
		expectedError error
	}{
		"should fail when updating movement amount exceeds credit limit": {
			id: fixture.MovementID,
			newMovement: fixture.MovementMock(
				fixture.AsMovementExpense(600000),
				fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
				fixture.WithMovementCreditCardID(&fixture.CreditCardID),
				fixture.WithMovementIsPaid(false),
			),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceRepo *MockInvoiceRepository,
				mockCreditCardRepo *MockCreditCardRepository,
			) {
				existing := fixture.MovementMock(
					fixture.AsMovementExpense(100000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementIsPaid(false),
				)
				existing.CreditCardInfo.InvoiceID = &fixture.InvoiceID

				invoice := fixture.InvoiceMock(
					fixture.WithInvoiceAmount(-100000),
					fixture.WithInvoiceIsPaid(false),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(domain.ErrCreditLimitInsufficient)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(existing, nil)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(existing, nil) /*lock*/
				mockInvoiceRepo.On("FindByID", *existing.CreditCardInfo.InvoiceID).Return(invoice, nil)
				mockInvoiceRepo.On("FindByIDForUpdate", mock.Anything, *existing.CreditCardInfo.InvoiceID).Return(invoice, nil) /*lock*/

				// Delta = -6000 - (-1000) = -5000
				// CreditCard com limite de 4000, tentando aumentar gasto em 5000
				creditCard := fixture.CreditCardMock(
					fixture.WithCreditCardLimit(400000),
				)
				mockCreditCardRepo.On("FindByID", fixture.CreditCardID).Return(creditCard, nil)
			},
			expectedError: domain.ErrCreditLimitInsufficient,
		},
		"should succeed when updating movement with sufficient credit limit": {
			id: fixture.MovementID,
			newMovement: fixture.MovementMock(
				fixture.AsMovementExpense(200000),
				fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
				fixture.WithMovementCreditCardID(&fixture.CreditCardID),
				fixture.WithMovementIsPaid(false),
			),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceRepo *MockInvoiceRepository,
				mockCreditCardRepo *MockCreditCardRepository,
			) {
				existing := fixture.MovementMock(
					fixture.AsMovementExpense(100000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementIsPaid(false),
				)
				existing.CreditCardInfo.InvoiceID = &fixture.InvoiceID

				invoice := fixture.InvoiceMock(
					fixture.WithInvoiceAmount(-100000),
					fixture.WithInvoiceIsPaid(false),
				)

				updated := fixture.MovementMock(
					fixture.AsMovementExpense(200000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementIsPaid(false),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(existing, nil)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(existing, nil) /*lock*/
				mockInvoiceRepo.On("FindByID", *existing.CreditCardInfo.InvoiceID).Return(invoice, nil)
				mockInvoiceRepo.On("FindByIDForUpdate", mock.Anything, *existing.CreditCardInfo.InvoiceID).Return(invoice, nil) /*lock*/

				// Delta = -2000 - (-1000) = -1000
				// CreditCard com limite de 3000, reduzindo em 1000
				creditCard := fixture.CreditCardMock(
					fixture.WithCreditCardLimit(300000),
				)
				mockCreditCardRepo.On("FindByID", fixture.CreditCardID).Return(creditCard, nil)

				newAmount := invoice.Amount + (-100000)
				updatedInvoice := invoice
				updatedInvoice.Amount = newAmount
				mockInvoiceRepo.On("AddAmount", mock.Anything, *invoice.ID, money.Cents(-100000)).Return(updatedInvoice, nil)

				mockCreditCardRepo.On("UpdateLimitDelta", mock.Anything, fixture.CreditCardID, money.Cents(-100000)).Return(creditCard, nil)

				mockMovRepo.On("Update", mock.Anything, fixture.MovementID, mock.Anything).Return(updated, nil)
			},
			expectedError: nil,
		},
		"should succeed when reducing movement amount (increases credit limit)": {
			id: fixture.MovementID,
			newMovement: fixture.MovementMock(
				fixture.AsMovementExpense(50000),
				fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
				fixture.WithMovementCreditCardID(&fixture.CreditCardID),
				fixture.WithMovementIsPaid(false),
			),
			mockSetup: func(
				mockMovRepo *MockMovementRepository,
				mockRecRepo *MockRecurrentRepository,
				mockWalletRepo *MockWalletRepository,
				mockSubCat *MockSubCategory,
				mockTxManager *MockTransactionManager,
				mockInvoiceRepo *MockInvoiceRepository,
				mockCreditCardRepo *MockCreditCardRepository,
			) {
				existing := fixture.MovementMock(
					fixture.AsMovementExpense(100000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementIsPaid(false),
				)
				existing.CreditCardInfo.InvoiceID = &fixture.InvoiceID

				invoice := fixture.InvoiceMock(
					fixture.WithInvoiceAmount(-100000),
					fixture.WithInvoiceIsPaid(false),
				)

				updated := fixture.MovementMock(
					fixture.AsMovementExpense(50000),
					fixture.WithMovementTypePayment(string(domain.TypePaymentCreditCard)),
					fixture.WithMovementCreditCardID(&fixture.CreditCardID),
					fixture.WithMovementIsPaid(false),
				)

				mockTxManager.On("WithTransaction", mock.Anything).
					Run(func(args mock.Arguments) {
						fn := args.Get(0).(func(*gorm.DB) error)
						_ = fn(nil)
					}).Return(nil)

				mockMovRepo.On("FindByID", fixture.MovementID).Return(existing, nil)
				mockMovRepo.On("FindByIDForUpdate", mock.Anything, fixture.MovementID).Return(existing, nil) /*lock*/
				mockInvoiceRepo.On("FindByID", *existing.CreditCardInfo.InvoiceID).Return(invoice, nil)
				mockInvoiceRepo.On("FindByIDForUpdate", mock.Anything, *existing.CreditCardInfo.InvoiceID).Return(invoice, nil) /*lock*/

				// Delta = -500 - (-1000) = +500 (aumenta limite disponível)
				creditCard := fixture.CreditCardMock(
					fixture.WithCreditCardLimit(100000),
				)
				mockCreditCardRepo.On("FindByID", fixture.CreditCardID).Return(creditCard, nil)

				newAmount := invoice.Amount + (50000)
				updatedInvoice := invoice
				updatedInvoice.Amount = newAmount
				mockInvoiceRepo.On("AddAmount", mock.Anything, *invoice.ID, money.Cents(50000)).Return(updatedInvoice, nil)

				mockCreditCardRepo.On("UpdateLimitDelta", mock.Anything, fixture.CreditCardID, money.Cents(50000)).Return(creditCard, nil)

				mockMovRepo.On("Update", mock.Anything, fixture.MovementID, mock.Anything).Return(updated, nil)
			},
			expectedError: nil,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			mockMovRepo := new(MockMovementRepository)
			mockRecRepo := new(MockRecurrentRepository)
			mockWalletRepo := new(MockWalletRepository)
			mockSubCat := new(MockSubCategory)
			mockTxManager := new(MockTransactionManager)
			mockInvoiceRepo := &MockInvoiceRepository{}
			mockCreditCardRepo := &MockCreditCardRepository{}

			if tt.mockSetup != nil {
				tt.mockSetup(mockMovRepo, mockRecRepo, mockWalletRepo, mockSubCat, mockTxManager, mockInvoiceRepo, mockCreditCardRepo)
			}

			usecase := NewMovement(
				mockMovRepo,
				mockRecRepo,
				mockWalletRepo,
				mockSubCat,
				mockInvoiceRepo,
				new(MockInvoice),
				mockCreditCardRepo,
				mockTxManager,
				nil,
			)

			_, err := usecase.UpdateOne(context.Background(), tt.id, tt.newMovement)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
			} else {
				assert.NoError(t, err)
			}

			mockCreditCardRepo.AssertExpectations(t)
			mockInvoiceRepo.AssertExpectations(t)
		})
	}
}

func TestMovement_ValidateCreditLimit(t *testing.T) {
	tests := map[string]struct {
		limit         money.Cents
		amount        money.Cents
		expectedError error
	}{
		"should return domain ErrCreditLimitInsufficient when amount exceeds the available limit": {
			limit:         500000,
			amount:        -600000,
			expectedError: domain.ErrCreditLimitInsufficient,
		},
		"should succeed when amount exactly consumes the available limit": {
			limit:  500000,
			amount: -500000,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			mockCreditCardRepo := &MockCreditCardRepository{}
			creditCard := fixture.CreditCardMock(fixture.WithCreditCardLimit(tc.limit))
			mockCreditCardRepo.On("FindByID", fixture.CreditCardID).Return(creditCard, nil)
			useCase := &Movement{creditCardRepo: mockCreditCardRepo}

			// Act
			err := useCase.validateCreditLimit(context.Background(), &fixture.CreditCardID, tc.amount)

			// Assert
			if tc.expectedError == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tc.expectedError)
		})
	}
}
