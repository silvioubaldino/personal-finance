package usecase

import (
	"context"
	"personal-finance/internal/domain/money"
	"testing"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/domain/fixture"
	"personal-finance/pkg/clock"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"gorm.io/gorm"
)

func TestCreditCard_Add(t *testing.T) {
	tests := map[string]struct {
		creditCardInput    domain.CreditCard
		mockSetup          func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager)
		expectedCreditCard domain.CreditCard
		expectedError      error
	}{
		"should add credit card with success": {
			creditCardInput: fixture.CreditCardMock(
				fixture.WithCreditCardName("Nubank"),
				fixture.WithCreditCardLimit(200000),
			),
			mockSetup: func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager) {
				creditCard := fixture.CreditCardMock(
					fixture.WithCreditCardName("Nubank"),
					fixture.WithCreditCardLimit(200000),
				)

				mockTxManager.On("WithTransaction", mock.Anything, mock.Anything).Return(nil)

				mockRepo.On("Add", mock.Anything, mock.Anything, mock.Anything).Return(creditCard, nil)
			},
			expectedCreditCard: fixture.CreditCardMock(
				fixture.WithCreditCardName("Nubank"),
				fixture.WithCreditCardLimit(200000),
			),
			expectedError: nil,
		},
		"should fail with invalid closing day": {
			creditCardInput: fixture.CreditCardMock(
				fixture.WithCreditCardClosingDay(35),
			),
			mockSetup: func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager) {
			},
			expectedCreditCard: domain.CreditCard{},
			expectedError:      ErrInvalidClosingDay,
		},
		"should fail with invalid due day": {
			creditCardInput: fixture.CreditCardMock(
				fixture.WithCreditCardDueDay(0),
			),
			mockSetup: func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager) {
			},
			expectedCreditCard: domain.CreditCard{},
			expectedError:      ErrInvalidDueDay,
		},
		"should fail with negative credit limit": {
			creditCardInput: fixture.CreditCardMock(
				fixture.WithCreditCardLimit(-100000),
			),
			mockSetup: func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager) {
			},
			expectedCreditCard: domain.CreditCard{},
			expectedError:      ErrInvalidCreditLimit,
		},
		"should fail with invalid color": {
			creditCardInput: fixture.CreditCardMock(
				fixture.WithCreditCardColor("invalid"),
			),
			mockSetup: func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager) {
			},
			expectedCreditCard: domain.CreditCard{},
			expectedError:      ErrInvalidColor,
		},
		"should fail when repo.Add returns error": {
			creditCardInput: fixture.CreditCardMock(
				fixture.WithCreditCardName("Nubank"),
				fixture.WithCreditCardLimit(200000),
			),
			mockSetup: func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager) {
				mockRepo.On("Add", mock.Anything, mock.Anything).Return(domain.CreditCard{}, assert.AnError)

				mockTxManager.On("WithTransaction", mock.Anything).Run(func(args mock.Arguments) {
					fn := args.Get(0).(func(*gorm.DB) error)
					fn(nil)
				}).Return(assert.AnError)
			},
			expectedCreditCard: domain.CreditCard{},
			expectedError:      assert.AnError,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			mockRepo := &MockCreditCardRepository{}
			mockTxManager := &MockTransactionManager{}
			mockInvoiceRepo := &MockInvoiceRepository{}

			tc.mockSetup(mockRepo, mockTxManager)

			useCase := NewCreditCard(mockRepo, mockInvoiceRepo, &MockMovementRepository{}, mockTxManager, nil)
			result, err := useCase.Add(context.Background(), tc.creditCardInput)

			assert.Equal(t, tc.expectedError, err)
			if tc.expectedError == nil {
				assert.Equal(t, tc.expectedCreditCard.Name, result.Name)
				assert.Equal(t, tc.expectedCreditCard.CreditLimit, result.CreditLimit)
				assert.Equal(t, tc.expectedCreditCard.ClosingDay, result.ClosingDay)
				assert.Equal(t, tc.expectedCreditCard.DueDay, result.DueDay)
			}

			mockRepo.AssertExpectations(t)
			mockTxManager.AssertExpectations(t)
		})
	}
}

func TestCreditCard_FindByID(t *testing.T) {
	tests := map[string]struct {
		creditCardID       uuid.UUID
		mockSetup          func(mockRepo *MockCreditCardRepository)
		expectedCreditCard domain.CreditCard
		expectedError      error
	}{
		"should find credit card by id with success": {
			creditCardID: fixture.CreditCardID,
			mockSetup: func(mockRepo *MockCreditCardRepository) {
				creditCard := fixture.CreditCardMock()
				mockRepo.On("FindByID", fixture.CreditCardID).Return(creditCard, nil)
			},
			expectedCreditCard: fixture.CreditCardMock(),
			expectedError:      nil,
		},
		"should fail when credit card not found": {
			creditCardID: fixture.CreditCardID,
			mockSetup: func(mockRepo *MockCreditCardRepository) {
				mockRepo.On("FindByID", fixture.CreditCardID).Return(domain.CreditCard{}, assert.AnError)
			},
			expectedCreditCard: domain.CreditCard{},
			expectedError:      assert.AnError,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			mockRepo := &MockCreditCardRepository{}
			mockTxManager := &MockTransactionManager{}
			mockInvoiceRepo := &MockInvoiceRepository{}

			tc.mockSetup(mockRepo)

			useCase := NewCreditCard(mockRepo, mockInvoiceRepo, &MockMovementRepository{}, mockTxManager, nil)
			result, err := useCase.FindByID(context.Background(), tc.creditCardID)

			if tc.expectedError != nil {
				assert.Error(t, err)
			} else {
				assert.Equal(t, tc.expectedError, err)
				assert.Equal(t, tc.expectedCreditCard.Name, result.Name)
				assert.Equal(t, tc.expectedCreditCard.CreditLimit, result.CreditLimit)
			}

			mockRepo.AssertExpectations(t)
		})
	}
}

func TestCreditCard_FindAll(t *testing.T) {
	tests := map[string]struct {
		mockSetup           func(mockRepo *MockCreditCardRepository)
		expectedCreditCards []domain.CreditCard
		expectedError       error
	}{
		"should find all credit cards with success": {
			mockSetup: func(mockRepo *MockCreditCardRepository) {
				creditCards := []domain.CreditCard{
					fixture.CreditCardMock(fixture.WithCreditCardName("Nubank")),
					fixture.CreditCardMock(fixture.WithCreditCardName("Inter")),
				}
				mockRepo.On("FindAll").Return(creditCards, nil)
			},
			expectedCreditCards: []domain.CreditCard{
				fixture.CreditCardMock(fixture.WithCreditCardName("Nubank")),
				fixture.CreditCardMock(fixture.WithCreditCardName("Inter")),
			},
			expectedError: nil,
		},
		"should return empty list when no credit cards found": {
			mockSetup: func(mockRepo *MockCreditCardRepository) {
				mockRepo.On("FindAll").Return([]domain.CreditCard{}, nil)
			},
			expectedCreditCards: []domain.CreditCard{},
			expectedError:       nil,
		},
		"should fail when repo.FindAll returns error": {
			mockSetup: func(mockRepo *MockCreditCardRepository) {
				mockRepo.On("FindAll").Return([]domain.CreditCard{}, assert.AnError)
			},
			expectedCreditCards: []domain.CreditCard{},
			expectedError:       assert.AnError,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			mockRepo := &MockCreditCardRepository{}
			mockTxManager := &MockTransactionManager{}
			mockInvoiceRepo := &MockInvoiceRepository{}

			tc.mockSetup(mockRepo)

			useCase := NewCreditCard(mockRepo, mockInvoiceRepo, &MockMovementRepository{}, mockTxManager, nil)
			result, err := useCase.FindAll(context.Background())

			if tc.expectedError != nil {
				assert.Error(t, err)
			} else {
				assert.Equal(t, tc.expectedError, err)
				assert.Equal(t, len(tc.expectedCreditCards), len(result))
				for i, expectedCard := range tc.expectedCreditCards {
					assert.Equal(t, expectedCard.Name, result[i].Name)
				}
			}

			mockRepo.AssertExpectations(t)
		})
	}
}

func TestCreditCard_Update(t *testing.T) {
	tests := map[string]struct {
		creditCardID       uuid.UUID
		creditCardInput    domain.CreditCard
		mockSetup          func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager)
		expectedCreditCard domain.CreditCard
		expectedError      error
	}{
		"should update credit card with success": {
			creditCardID: fixture.CreditCardID,
			creditCardInput: fixture.CreditCardMock(
				fixture.WithCreditCardName("Nubank Updated"),
			),
			mockSetup: func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager) {
				updatedCreditCard := fixture.CreditCardMock(
					fixture.WithCreditCardName("Nubank Updated"),
				)

				mockTxManager.On("WithTransaction", mock.Anything, mock.Anything).Return(nil)

				mockRepo.On("Update", mock.Anything, mock.Anything, mock.Anything).Return(updatedCreditCard, nil)
			},
			expectedCreditCard: fixture.CreditCardMock(
				fixture.WithCreditCardName("Nubank Updated"),
			),
			expectedError: nil,
		},
		"should fail with invalid closing day": {
			creditCardID: fixture.CreditCardID,
			creditCardInput: fixture.CreditCardMock(
				fixture.WithCreditCardClosingDay(40),
			),
			mockSetup: func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager) {
			},
			expectedCreditCard: domain.CreditCard{},
			expectedError:      ErrInvalidClosingDay,
		},
		"should fail when repo.Update returns error": {
			creditCardID: fixture.CreditCardID,
			creditCardInput: fixture.CreditCardMock(
				fixture.WithCreditCardName("Nubank Updated"),
			),
			mockSetup: func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager) {
				mockRepo.On("Update", mock.Anything, fixture.CreditCardID, mock.Anything).Return(domain.CreditCard{}, assert.AnError)

				mockTxManager.On("WithTransaction", mock.Anything).Run(func(args mock.Arguments) {
					fn := args.Get(0).(func(*gorm.DB) error)
					fn(nil)
				}).Return(assert.AnError)
			},
			expectedCreditCard: domain.CreditCard{},
			expectedError:      assert.AnError,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			mockRepo := &MockCreditCardRepository{}
			mockTxManager := &MockTransactionManager{}
			mockInvoiceRepo := &MockInvoiceRepository{}

			tc.mockSetup(mockRepo, mockTxManager)

			useCase := NewCreditCard(mockRepo, mockInvoiceRepo, &MockMovementRepository{}, mockTxManager, nil)
			result, err := useCase.Update(context.Background(), tc.creditCardID, tc.creditCardInput)

			assert.Equal(t, tc.expectedError, err)
			if tc.expectedError == nil {
				assert.Equal(t, tc.expectedCreditCard.Name, result.Name)
			}

			mockRepo.AssertExpectations(t)
			mockTxManager.AssertExpectations(t)
		})
	}
}

func TestCreditCard_Delete(t *testing.T) {
	tests := map[string]struct {
		creditCardID  uuid.UUID
		mockSetup     func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager)
		expectedError error
	}{
		"should delete credit card with success": {
			creditCardID: fixture.CreditCardID,
			mockSetup: func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager) {
				mockTxManager.On("WithTransaction", mock.Anything, mock.Anything).Return(nil)

				mockRepo.On("Delete", mock.Anything, mock.Anything).Return(nil)
			},
			expectedError: nil,
		},
		"should fail when repo.Delete returns error": {
			creditCardID: fixture.CreditCardID,
			mockSetup: func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager) {
				mockRepo.On("Delete", mock.Anything, fixture.CreditCardID).Return(assert.AnError)

				mockTxManager.On("WithTransaction", mock.Anything).Run(func(args mock.Arguments) {
					fn := args.Get(0).(func(*gorm.DB) error)
					fn(nil)
				}).Return(assert.AnError)
			},
			expectedError: assert.AnError,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			mockRepo := &MockCreditCardRepository{}
			mockTxManager := &MockTransactionManager{}
			mockInvoiceRepo := &MockInvoiceRepository{}

			tc.mockSetup(mockRepo, mockTxManager)

			useCase := NewCreditCard(mockRepo, mockInvoiceRepo, &MockMovementRepository{}, mockTxManager, nil)
			err := useCase.Delete(context.Background(), tc.creditCardID)

			if tc.expectedError != nil {
				assert.Error(t, err)
			} else {
				assert.Equal(t, tc.expectedError, err)
			}

			mockRepo.AssertExpectations(t)
			mockTxManager.AssertExpectations(t)
		})
	}
}

func TestCreditCard_FindWithOpenInvoices(t *testing.T) {
	saoPauloTZ, _ := time.LoadLocation("America/Sao_Paulo")
	midDecember := time.Date(2026, 12, 15, 10, 0, 0, 0, saoPauloTZ)
	lastMinuteOfDecember := time.Date(2026, 12, 31, 23, 30, 0, 0, saoPauloTZ)

	staleZeroID := uuid.New()
	staleID := uuid.New()
	currentID := uuid.New()
	nextID := uuid.New()
	advanceID := uuid.New()

	staleZero := fixture.InvoiceMock(fixture.WithID(staleZeroID), fixture.WithInvoiceAmount(0),
		fixture.WithInvoiceDueDate(time.Date(2025, 11, 9, 0, 0, 0, 0, time.UTC)))
	stale := fixture.InvoiceMock(fixture.WithID(staleID), fixture.WithInvoiceAmount(-24957),
		fixture.WithInvoiceDueDate(time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)))
	current := fixture.InvoiceMock(fixture.WithID(currentID), fixture.WithInvoiceAmount(-43895),
		fixture.WithInvoiceDueDate(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)))
	next := fixture.InvoiceMock(fixture.WithID(nextID), fixture.WithInvoiceAmount(-5573),
		fixture.WithInvoiceDueDate(time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)))
	advanceDate := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	advance := domain.Movement{
		ID: &advanceID, Amount: -10000, Date: &advanceDate, TypePayment: domain.TypePaymentInvoiceAdvancePayment,
		CreditCardInfo: &domain.CreditCardMovement{InvoiceID: &currentID},
	}

	type expectedInvoice struct {
		id        uuid.UUID
		advance   money.Cents
		remaining money.Cents
	}

	tests := map[string]struct {
		now           time.Time
		mockSetup     func(mockRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository, mockMovementRepo *MockMovementRepository)
		expectedCards int
		expected      []expectedInvoice
		expectedError error
	}{
		"should keep only unpaid invoices due from the current month on, oldest due first, with advances": {
			now: midDecember,
			mockSetup: func(mockRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository, mockMovementRepo *MockMovementRepository) {
				creditCards := []domain.CreditCard{fixture.CreditCardMock(fixture.WithCreditCardName("Inter"))}
				mockRepo.On("FindAll").Return(creditCards, nil)
				mockInvoiceRepo.On("FindOpenByCreditCard", *creditCards[0].ID).
					Return([]domain.Invoice{next, staleZero, current, stale}, nil)
				mockMovementRepo.On("FindAdvancePaymentsByInvoiceIDs", []uuid.UUID{currentID, nextID}).
					Return(domain.MovementList{advance}, nil)
			},
			expectedCards: 1,
			expected: []expectedInvoice{
				{id: currentID, advance: -10000, remaining: -33895},
				{id: nextID, advance: 0, remaining: -5573},
			},
		},
		"should drop a stale unpaid invoice with zero amount": {
			now: midDecember,
			mockSetup: func(mockRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository, mockMovementRepo *MockMovementRepository) {
				creditCards := []domain.CreditCard{fixture.CreditCardMock(fixture.WithCreditCardName("Santander"))}
				mockRepo.On("FindAll").Return(creditCards, nil)
				mockInvoiceRepo.On("FindOpenByCreditCard", *creditCards[0].ID).Return([]domain.Invoice{staleZero}, nil)
			},
			expectedCards: 1,
			expected:      []expectedInvoice{},
		},
		"should use the Sao Paulo month when UTC already turned the month": {
			now: lastMinuteOfDecember,
			mockSetup: func(mockRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository, mockMovementRepo *MockMovementRepository) {
				creditCards := []domain.CreditCard{fixture.CreditCardMock(fixture.WithCreditCardName("Inter"))}
				mockRepo.On("FindAll").Return(creditCards, nil)
				mockInvoiceRepo.On("FindOpenByCreditCard", *creditCards[0].ID).Return([]domain.Invoice{current}, nil)
				mockMovementRepo.On("FindAdvancePaymentsByInvoiceIDs", []uuid.UUID{currentID}).
					Return(domain.MovementList{}, nil)
			},
			expectedCards: 1,
			expected:      []expectedInvoice{{id: currentID, advance: 0, remaining: -43895}},
		},
		"should return empty list when no credit cards found": {
			now: midDecember,
			mockSetup: func(mockRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository, mockMovementRepo *MockMovementRepository) {
				mockRepo.On("FindAll").Return([]domain.CreditCard{}, nil)
			},
			expectedCards: 0,
		},
		"should fail when repo.FindAll returns error": {
			now: midDecember,
			mockSetup: func(mockRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository, mockMovementRepo *MockMovementRepository) {
				mockRepo.On("FindAll").Return([]domain.CreditCard{}, assert.AnError)
			},
			expectedError: assert.AnError,
		},
		"should fail when FindOpenByCreditCard returns error": {
			now: midDecember,
			mockSetup: func(mockRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository, mockMovementRepo *MockMovementRepository) {
				creditCards := []domain.CreditCard{fixture.CreditCardMock(fixture.WithCreditCardName("Nubank"))}
				mockRepo.On("FindAll").Return(creditCards, nil)
				mockInvoiceRepo.On("FindOpenByCreditCard", *creditCards[0].ID).Return([]domain.Invoice{}, assert.AnError)
			},
			expectedError: assert.AnError,
		},
		"should fail when advance payments lookup returns error": {
			now: midDecember,
			mockSetup: func(mockRepo *MockCreditCardRepository, mockInvoiceRepo *MockInvoiceRepository, mockMovementRepo *MockMovementRepository) {
				creditCards := []domain.CreditCard{fixture.CreditCardMock(fixture.WithCreditCardName("Nubank"))}
				mockRepo.On("FindAll").Return(creditCards, nil)
				mockInvoiceRepo.On("FindOpenByCreditCard", *creditCards[0].ID).Return([]domain.Invoice{current}, nil)
				mockMovementRepo.On("FindAdvancePaymentsByInvoiceIDs", []uuid.UUID{currentID}).
					Return(domain.MovementList{}, assert.AnError)
			},
			expectedError: assert.AnError,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			mockRepo := &MockCreditCardRepository{}
			mockInvoiceRepo := &MockInvoiceRepository{}
			mockMovementRepo := &MockMovementRepository{}
			mockTxManager := &MockTransactionManager{}

			tc.mockSetup(mockRepo, mockInvoiceRepo, mockMovementRepo)

			useCase := NewCreditCard(mockRepo, mockInvoiceRepo, mockMovementRepo, mockTxManager, nil)
			result, err := useCase.FindWithOpenInvoices(clock.WithNow(context.Background(), tc.now))

			if tc.expectedError != nil {
				assert.ErrorIs(t, err, tc.expectedError)
				return
			}
			assert.NoError(t, err)
			assert.Len(t, result, tc.expectedCards)
			if tc.expectedCards == 0 {
				return
			}
			assert.Len(t, result[0].OpenInvoices, len(tc.expected))
			for i, want := range tc.expected {
				got := result[0].OpenInvoices[i]
				assert.Equal(t, want.id, *got.ID)
				assert.Equal(t, want.advance, got.AdvancePaidAmount)
				assert.Equal(t, want.remaining, got.RemainingAmount)
			}
			mockRepo.AssertExpectations(t)
			mockInvoiceRepo.AssertExpectations(t)
			mockMovementRepo.AssertExpectations(t)
		})
	}
}

func TestCreditCard_Update_NegativeCreditLimit(t *testing.T) {
	type (
		input struct {
			limit money.Cents
		}
		expected struct {
			err error
		}
	)

	tests := map[string]struct {
		// input
		input input
		// mocks
		mockSetup func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager, card domain.CreditCard)
		// expected
		expected expected
	}{
		"should accept the current negative limit": {
			input: input{limit: -35020},
			mockSetup: func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager, card domain.CreditCard) {
				mockRepo.On("FindByID", fixture.CreditCardID).Return(fixture.CreditCardMock(fixture.WithCreditCardLimit(-35020)), nil)
				mockRepo.On("Update", mock.Anything, fixture.CreditCardID, card).Return(card, nil)
				mockTxManager.On("WithTransaction", mock.Anything).Return(nil)
			},
			expected: expected{},
		},
		"should reject a different negative limit": {
			input: input{limit: -1000},
			mockSetup: func(mockRepo *MockCreditCardRepository, _ *MockTransactionManager, _ domain.CreditCard) {
				mockRepo.On("FindByID", fixture.CreditCardID).Return(fixture.CreditCardMock(fixture.WithCreditCardLimit(-35020)), nil)
			},
			expected: expected{err: ErrInvalidCreditLimit},
		},
		"should return the error when the current card cannot be read": {
			input: input{limit: -1000},
			mockSetup: func(mockRepo *MockCreditCardRepository, _ *MockTransactionManager, _ domain.CreditCard) {
				mockRepo.On("FindByID", fixture.CreditCardID).Return(domain.CreditCard{}, assert.AnError)
			},
			expected: expected{err: assert.AnError},
		},
		"should not read the current card when the limit is not negative": {
			input: input{limit: 0},
			mockSetup: func(mockRepo *MockCreditCardRepository, mockTxManager *MockTransactionManager, card domain.CreditCard) {
				mockRepo.On("Update", mock.Anything, fixture.CreditCardID, card).Return(card, nil)
				mockTxManager.On("WithTransaction", mock.Anything).Return(nil)
			},
			expected: expected{},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				mockRepo      = &MockCreditCardRepository{}
				mockTxManager = &MockTransactionManager{}
				card          = fixture.CreditCardMock(fixture.WithCreditCardLimit(tc.input.limit))
				useCase       = NewCreditCard(mockRepo, &MockInvoiceRepository{}, &MockMovementRepository{}, mockTxManager, nil)
			)
			defer mockRepo.AssertExpectations(t)
			tc.mockSetup(mockRepo, mockTxManager, card)

			// Act
			_, err := useCase.Update(context.Background(), fixture.CreditCardID, card)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
		})
	}
}
