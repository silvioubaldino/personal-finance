package usecase

import (
	"context"
	"time"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"gorm.io/gorm"
)

type MockMovementRepository struct {
	mock.Mock
}

func (m *MockMovementRepository) Add(_ context.Context, tx *gorm.DB, movement domain.Movement) (domain.Movement, error) {
	args := m.Called(tx, movement)
	return args.Get(0).(domain.Movement), args.Error(1)
}

func (m *MockMovementRepository) FindByPeriod(_ context.Context, period domain.Period) (domain.MovementList, error) {
	args := m.Called(period)
	return args.Get(0).(domain.MovementList), args.Error(1)
}

func (m *MockMovementRepository) UpdateIsPaid(_ context.Context, tx *gorm.DB, id uuid.UUID, movement domain.Movement) (domain.Movement, error) {
	args := m.Called(tx, id, movement)
	return args.Get(0).(domain.Movement), args.Error(1)
}

func (m *MockMovementRepository) FindByID(_ context.Context, id uuid.UUID) (domain.Movement, error) {
	args := m.Called(id)
	return args.Get(0).(domain.Movement), args.Error(1)
}

func (m *MockMovementRepository) FindByPairID(_ context.Context, pairID uuid.UUID) (domain.MovementList, error) {
	args := m.Called(pairID)
	return args.Get(0).(domain.MovementList), args.Error(1)
}

func (m *MockMovementRepository) FindByInstallmentGroupFromNumber(_ context.Context, groupID uuid.UUID, fromNumber int) (domain.MovementList, error) {
	args := m.Called(groupID, fromNumber)
	return args.Get(0).(domain.MovementList), args.Error(1)
}

func (m *MockMovementRepository) FindByInvoiceID(_ context.Context, invoiceID uuid.UUID) (domain.MovementList, error) {
	args := m.Called(invoiceID)
	return args.Get(0).(domain.MovementList), args.Error(1)
}

func (m *MockMovementRepository) FindByInvoiceIDs(_ context.Context, invoiceIDs []uuid.UUID) (domain.MovementList, error) {
	args := m.Called(invoiceIDs)
	return args.Get(0).(domain.MovementList), args.Error(1)
}

func (m *MockMovementRepository) FindAdvancePaymentsByInvoiceIDs(_ context.Context, invoiceIDs []uuid.UUID) (domain.MovementList, error) {
	args := m.Called(invoiceIDs)
	return args.Get(0).(domain.MovementList), args.Error(1)
}

func (m *MockMovementRepository) FindInvoicePaymentByInvoiceID(_ context.Context, invoiceID uuid.UUID) (domain.Movement, error) {
	args := m.Called(invoiceID)
	return args.Get(0).(domain.Movement), args.Error(1)
}

func (m *MockMovementRepository) Update(_ context.Context, tx *gorm.DB, id uuid.UUID, movement domain.Movement) (domain.Movement, error) {
	args := m.Called(tx, id, movement)
	return args.Get(0).(domain.Movement), args.Error(1)
}

func (m *MockMovementRepository) Delete(_ context.Context, tx *gorm.DB, id uuid.UUID) error {
	args := m.Called(tx, id)
	return args.Error(0)
}

func (m *MockMovementRepository) FindAllByRecurrentID(_ context.Context, recurrentID uuid.UUID) (domain.MovementList, error) {
	args := m.Called(recurrentID)
	return args.Get(0).(domain.MovementList), args.Error(1)
}

func (m *MockMovementRepository) DeleteAllByRecurrentID(_ context.Context, tx *gorm.DB, recurrentID uuid.UUID) error {
	args := m.Called(tx, recurrentID)
	return args.Error(0)
}

func (m *MockMovementRepository) ReassignRecurrentID(_ context.Context, tx *gorm.DB, fromID, toID uuid.UUID) error {
	args := m.Called(tx, fromID, toID)
	return args.Error(0)
}

func (m *MockMovementRepository) DeleteByInvoiceID(_ context.Context, tx *gorm.DB, invoiceID uuid.UUID) error {
	args := m.Called(tx, invoiceID)
	return args.Error(0)
}

func (m *MockMovementRepository) PayByInvoiceID(_ context.Context, tx *gorm.DB, invoiceID uuid.UUID) error {
	args := m.Called(tx, invoiceID)
	return args.Error(0)
}

func (m *MockMovementRepository) FindByIDForUpdate(_ context.Context, tx *gorm.DB, id uuid.UUID) (domain.Movement, error) {
	args := m.Called(tx, id)
	return args.Get(0).(domain.Movement), args.Error(1)
}

func (m *MockMovementRepository) FindByPairIDForUpdate(_ context.Context, tx *gorm.DB, pairID uuid.UUID) (domain.MovementList, error) {
	args := m.Called(tx, pairID)
	return args.Get(0).(domain.MovementList), args.Error(1)
}

func (m *MockMovementRepository) RevertPayByInvoiceID(_ context.Context, tx *gorm.DB, invoiceID uuid.UUID) error {
	args := m.Called(tx, invoiceID)
	return args.Error(0)
}

type MockRecurrentRepository struct {
	mock.Mock
}

func (m *MockRecurrentRepository) Add(_ context.Context, tx *gorm.DB, recurrent domain.RecurrentMovement) (domain.RecurrentMovement, error) {
	args := m.Called(tx, recurrent)
	return args.Get(0).(domain.RecurrentMovement), args.Error(1)
}

func (m *MockRecurrentRepository) FindByMonth(_ context.Context, month time.Time) ([]domain.RecurrentMovement, error) {
	args := m.Called(month)
	return args.Get(0).([]domain.RecurrentMovement), args.Error(1)
}

func (m *MockRecurrentRepository) FindByID(_ context.Context, id uuid.UUID) (domain.RecurrentMovement, error) {
	args := m.Called(id)
	return args.Get(0).(domain.RecurrentMovement), args.Error(1)
}

func (m *MockRecurrentRepository) Update(_ context.Context, tx *gorm.DB, id *uuid.UUID, newRecurrent domain.RecurrentMovement) (domain.RecurrentMovement, error) {
	args := m.Called(tx, id, newRecurrent)
	return args.Get(0).(domain.RecurrentMovement), args.Error(1)
}

func (m *MockRecurrentRepository) Delete(_ context.Context, tx *gorm.DB, id *uuid.UUID) error {
	args := m.Called(tx, id)
	return args.Error(0)
}

type MockWalletRepository struct {
	mock.Mock
}

func (m *MockWalletRepository) Add(_ context.Context, wallet domain.Wallet) (domain.Wallet, error) {
	args := m.Called(wallet)
	return args.Get(0).(domain.Wallet), args.Error(1)
}

func (m *MockWalletRepository) AddConsistent(_ context.Context, tx *gorm.DB, wallet domain.Wallet) (domain.Wallet, error) {
	args := m.Called(tx, wallet)
	return args.Get(0).(domain.Wallet), args.Error(1)
}

func (m *MockWalletRepository) FindByID(_ context.Context, id *uuid.UUID) (domain.Wallet, error) {
	args := m.Called(id)
	return args.Get(0).(domain.Wallet), args.Error(1)
}

func (m *MockWalletRepository) FindAll(_ context.Context) ([]domain.Wallet, error) {
	args := m.Called()
	return args.Get(0).([]domain.Wallet), args.Error(1)
}

func (m *MockWalletRepository) Update(_ context.Context, wallet domain.Wallet) (domain.Wallet, error) {
	args := m.Called(wallet)
	return args.Get(0).(domain.Wallet), args.Error(1)
}

func (m *MockWalletRepository) AddBalance(_ context.Context, tx *gorm.DB, walletID *uuid.UUID, delta float64) error {
	args := m.Called(tx, walletID, delta)
	return args.Error(0)
}

func (m *MockWalletRepository) Delete(_ context.Context, id *uuid.UUID) error {
	args := m.Called(id)
	return args.Error(0)
}

func (m *MockWalletRepository) RecalculateBalance(_ context.Context, walletID *uuid.UUID) error {
	args := m.Called(walletID)
	return args.Error(0)
}

type MockSubCategory struct {
	mock.Mock
}

func (m *MockSubCategory) Add(_ context.Context, subcategory domain.SubCategory) (domain.SubCategory, error) {
	args := m.Called(subcategory)
	return args.Get(0).(domain.SubCategory), args.Error(1)
}

func (m *MockSubCategory) FindAll(_ context.Context) (domain.SubCategoryList, error) {
	args := m.Called()
	return args.Get(0).(domain.SubCategoryList), args.Error(1)
}

func (m *MockSubCategory) FindByID(_ context.Context, id uuid.UUID) (domain.SubCategory, error) {
	args := m.Called(id)
	return args.Get(0).(domain.SubCategory), args.Error(1)
}

func (m *MockSubCategory) FindByCategoryID(_ context.Context, categoryID uuid.UUID) (domain.SubCategoryList, error) {
	args := m.Called(categoryID)
	return args.Get(0).(domain.SubCategoryList), args.Error(1)
}

func (m *MockSubCategory) IsSubCategoryBelongsToCategory(_ context.Context, subCategoryID uuid.UUID, categoryID uuid.UUID) (bool, error) {
	args := m.Called(subCategoryID, categoryID)
	return args.Bool(0), args.Error(1)
}

func (m *MockSubCategory) Update(_ context.Context, id uuid.UUID, subcategory domain.SubCategory) (domain.SubCategory, error) {
	args := m.Called(id, subcategory)
	return args.Get(0).(domain.SubCategory), args.Error(1)
}

func (m *MockSubCategory) Delete(_ context.Context, id uuid.UUID) error {
	args := m.Called(id)
	return args.Error(0)
}

type MockTransactionManager struct {
	mock.Mock
}

func (m *MockTransactionManager) WithTransaction(_ context.Context, fn func(tx *gorm.DB) error) error {
	args := m.Called(fn)

	if len(args) > 0 && args.Get(0) == nil {
		txFunc := fn
		if err := txFunc(nil); err != nil {
			return err
		}
	}

	return args.Error(0)
}

type MockCreditCardRepository struct {
	mock.Mock
}

func (m *MockCreditCardRepository) Add(_ context.Context, tx *gorm.DB, creditCard domain.CreditCard) (domain.CreditCard, error) {
	args := m.Called(tx, creditCard)
	return args.Get(0).(domain.CreditCard), args.Error(1)
}

func (m *MockCreditCardRepository) FindAll(_ context.Context) ([]domain.CreditCard, error) {
	args := m.Called()
	return args.Get(0).([]domain.CreditCard), args.Error(1)
}

func (m *MockCreditCardRepository) FindByID(_ context.Context, id uuid.UUID) (domain.CreditCard, error) {
	args := m.Called(id)
	return args.Get(0).(domain.CreditCard), args.Error(1)
}

func (m *MockCreditCardRepository) FindNameByID(_ context.Context, id uuid.UUID) (string, error) {
	args := m.Called(id)
	return args.String(0), args.Error(1)
}

func (m *MockCreditCardRepository) Update(_ context.Context, tx *gorm.DB, id uuid.UUID, creditCard domain.CreditCard) (domain.CreditCard, error) {
	args := m.Called(tx, id, creditCard)
	return args.Get(0).(domain.CreditCard), args.Error(1)
}

func (m *MockCreditCardRepository) UpdateLimitDelta(_ context.Context, tx *gorm.DB, id uuid.UUID, delta float64) (domain.CreditCard, error) {
	args := m.Called(tx, id, delta)
	return args.Get(0).(domain.CreditCard), args.Error(1)
}

func (m *MockCreditCardRepository) Delete(_ context.Context, tx *gorm.DB, id uuid.UUID) error {
	args := m.Called(tx, id)
	return args.Error(0)
}

type MockInvoiceRepository struct {
	mock.Mock
}

func (m *MockInvoiceRepository) Add(_ context.Context, tx *gorm.DB, invoice domain.Invoice) (domain.Invoice, error) {
	args := m.Called(tx, invoice)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockInvoiceRepository) FindByID(_ context.Context, id uuid.UUID) (domain.Invoice, error) {
	args := m.Called(id)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockInvoiceRepository) FindByPeriod(_ context.Context, period domain.Period) ([]domain.Invoice, error) {
	args := m.Called(period)
	return args.Get(0).([]domain.Invoice), args.Error(1)
}

func (m *MockInvoiceRepository) FindOpenByMonth(_ context.Context, date time.Time) ([]domain.Invoice, error) {
	args := m.Called(date)
	return args.Get(0).([]domain.Invoice), args.Error(1)
}

func (m *MockInvoiceRepository) FindByMonth(_ context.Context, date time.Time) ([]domain.Invoice, error) {
	args := m.Called(date)
	return args.Get(0).([]domain.Invoice), args.Error(1)
}

func (m *MockInvoiceRepository) FindByMonthAndCreditCard(_ context.Context, date time.Time, creditCardID uuid.UUID) (domain.Invoice, error) {
	args := m.Called(date, creditCardID)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockInvoiceRepository) FindOpenByCreditCard(_ context.Context, creditCardID uuid.UUID) ([]domain.Invoice, error) {
	args := m.Called(creditCardID)
	return args.Get(0).([]domain.Invoice), args.Error(1)
}

func (m *MockInvoiceRepository) FindByIDForUpdate(_ context.Context, tx *gorm.DB, id uuid.UUID) (domain.Invoice, error) {
	args := m.Called(tx, id)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockInvoiceRepository) AddAmount(_ context.Context, tx *gorm.DB, id uuid.UUID, delta float64) (domain.Invoice, error) {
	args := m.Called(tx, id, delta)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockInvoiceRepository) UpdateStatus(ctx context.Context, tx *gorm.DB, id uuid.UUID, isPaid bool, paymentDate *time.Time, walletID *uuid.UUID) (domain.Invoice, error) {
	args := m.Called(ctx, tx, id, isPaid, paymentDate, walletID)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockInvoiceRepository) FindUnpaid(_ context.Context) ([]domain.Invoice, error) {
	args := m.Called()
	return args.Get(0).([]domain.Invoice), args.Error(1)
}

type MockInvoice struct {
	mock.Mock
}

func (m *MockInvoice) FindOrCreateInvoiceForMovement(ctx context.Context, invoiceID *uuid.UUID, creditCardID *uuid.UUID, movementDate time.Time) (domain.Invoice, error) {
	args := m.Called(ctx, invoiceID, creditCardID, movementDate)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockInvoice) UpdateAmount(_ context.Context, id uuid.UUID, amount float64) (domain.Invoice, error) {
	args := m.Called(id, amount)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockInvoice) FindDetailedInvoicesByPeriod(ctx context.Context, period domain.Period) ([]domain.DetailedInvoice, error) {
	args := m.Called(ctx, period)
	return args.Get(0).([]domain.DetailedInvoice), args.Error(1)
}

// --- Statement mocks ---

type MockStatementVisionGateway struct {
	mock.Mock
}

func (m *MockStatementVisionGateway) ExtractMovements(_ context.Context, fileBytes []byte, mimeType, sourceType string) (domain.StatementExtractResult, error) {
	args := m.Called(fileBytes, mimeType, sourceType)
	return args.Get(0).(domain.StatementExtractResult), args.Error(1)
}

type MockStatementPDFDecryptor struct {
	mock.Mock
}

func (m *MockStatementPDFDecryptor) Prepare(_ context.Context, fileBytes []byte, password string) ([]byte, error) {
	args := m.Called(fileBytes, password)
	return args.Get(0).([]byte), args.Error(1)
}

type MockStatementClassificationGateway struct {
	mock.Mock
}

func (m *MockStatementClassificationGateway) ClassifyMovements(_ context.Context, movements []domain.ExtractedMovement, categories []domain.Category) ([]domain.CategorySuggestion, error) {
	args := m.Called(movements, categories)
	return args.Get(0).([]domain.CategorySuggestion), args.Error(1)
}

type MockStatementMovementRepository struct {
	mock.Mock
}

func (m *MockStatementMovementRepository) Add(_ context.Context, tx *gorm.DB, movement domain.Movement) (domain.Movement, error) {
	args := m.Called(tx, movement)
	return args.Get(0).(domain.Movement), args.Error(1)
}

func (m *MockStatementMovementRepository) FindExistingHashes(_ context.Context, userID string, hashes []string) (map[string]bool, error) {
	args := m.Called(userID, hashes)
	return args.Get(0).(map[string]bool), args.Error(1)
}

func (m *MockStatementMovementRepository) FindByRecurrentIDAndMonth(_ context.Context, recurrentID uuid.UUID, month time.Time) (*domain.Movement, error) {
	args := m.Called(recurrentID, month)
	result := args.Get(0)
	if result == nil {
		return nil, args.Error(1)
	}
	return result.(*domain.Movement), args.Error(1)
}

func (m *MockStatementMovementRepository) UpdateStatementLink(_ context.Context, tx *gorm.DB, id uuid.UUID, movement domain.Movement) (domain.Movement, error) {
	args := m.Called(tx, id, movement)
	return args.Get(0).(domain.Movement), args.Error(1)
}

func (m *MockStatementMovementRepository) FindRecentCategorizedByNormalizedDescription(_ context.Context, normalizedDesc string) (*uuid.UUID, *uuid.UUID, error) {
	args := m.Called(normalizedDesc)
	catID := args.Get(0)
	subCatID := args.Get(1)
	var cat, sub *uuid.UUID
	if catID != nil {
		v := catID.(uuid.UUID)
		cat = &v
	}
	if subCatID != nil {
		v := subCatID.(uuid.UUID)
		sub = &v
	}
	return cat, sub, args.Error(2)
}

func (m *MockStatementMovementRepository) FindInstallmentCandidatesByCreditCard(_ context.Context, creditCardID uuid.UUID, totalInstallments int) (domain.MovementList, error) {
	args := m.Called(creditCardID, totalInstallments)
	return args.Get(0).(domain.MovementList), args.Error(1)
}

func (m *MockStatementMovementRepository) FindByInstallmentGroupFromNumber(_ context.Context, groupID uuid.UUID, fromNumber int) (domain.MovementList, error) {
	args := m.Called(groupID, fromNumber)
	return args.Get(0).(domain.MovementList), args.Error(1)
}

func (m *MockStatementMovementRepository) FindInvoicePaymentByInvoiceID(_ context.Context, invoiceID uuid.UUID) (domain.Movement, error) {
	args := m.Called(invoiceID)
	return args.Get(0).(domain.Movement), args.Error(1)
}

func (m *MockStatementMovementRepository) UpdateAmount(_ context.Context, tx *gorm.DB, id uuid.UUID, amount float64) (domain.Movement, error) {
	args := m.Called(tx, id, amount)
	return args.Get(0).(domain.Movement), args.Error(1)
}

type MockStatementCategoryRepository struct {
	mock.Mock
}

func (m *MockStatementCategoryRepository) FindAll(_ context.Context) ([]domain.Category, error) {
	args := m.Called()
	return args.Get(0).([]domain.Category), args.Error(1)
}

// --- Statement invoice/creditcard mocks ---

type MockStatementInvoiceUseCase struct {
	mock.Mock
}

func (m *MockStatementInvoiceUseCase) FindOrCreateInvoiceForMovement(_ context.Context, invoiceID *uuid.UUID, creditCardID *uuid.UUID, movementDate time.Time) (domain.Invoice, error) {
	args := m.Called(invoiceID, creditCardID, movementDate)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockStatementInvoiceUseCase) FindUnpaid(_ context.Context) ([]domain.Invoice, error) {
	args := m.Called()
	return args.Get(0).([]domain.Invoice), args.Error(1)
}

func (m *MockStatementInvoiceUseCase) FindByID(_ context.Context, id uuid.UUID) (domain.Invoice, error) {
	args := m.Called(id)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockStatementInvoiceUseCase) PayInvoice(_ context.Context, id uuid.UUID, input PayInvoiceInput) (domain.Invoice, error) {
	args := m.Called(id, input)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockStatementInvoiceUseCase) AdvancePayment(_ context.Context, id uuid.UUID, input AdvancePaymentInput) (domain.Invoice, error) {
	args := m.Called(id, input)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

type MockStatementCreditCardRepository struct {
	mock.Mock
}

func (m *MockStatementCreditCardRepository) FindByID(_ context.Context, id uuid.UUID) (domain.CreditCard, error) {
	args := m.Called(id)
	return args.Get(0).(domain.CreditCard), args.Error(1)
}

func (m *MockStatementCreditCardRepository) UpdateLimitDelta(_ context.Context, tx *gorm.DB, id uuid.UUID, delta float64) (domain.CreditCard, error) {
	args := m.Called(tx, id, delta)
	return args.Get(0).(domain.CreditCard), args.Error(1)
}

// --- Plan limits ---

type PlanLimitsValidatorInterface interface {
	ValidateWalletCreation(ctx context.Context) error
	ValidateCreditCardCreation(ctx context.Context) error
	ValidateMovementCreation(ctx context.Context) error
	ValidateRecurrenceCreation(ctx context.Context) error
}

type MockPlanLimitsValidator struct {
	mock.Mock
}

func (m *MockPlanLimitsValidator) ValidateWalletCreation(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *MockPlanLimitsValidator) ValidateCreditCardCreation(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *MockPlanLimitsValidator) ValidateMovementCreation(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *MockPlanLimitsValidator) ValidateRecurrenceCreation(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

// --- Estimate mocks ---

type MockCategoryRepository struct {
	mock.Mock
}

func (m *MockCategoryRepository) Add(_ context.Context, category domain.Category) (domain.Category, error) {
	args := m.Called(category)
	return args.Get(0).(domain.Category), args.Error(1)
}

func (m *MockCategoryRepository) FindAll(_ context.Context) ([]domain.Category, error) {
	args := m.Called()
	return args.Get(0).([]domain.Category), args.Error(1)
}

func (m *MockCategoryRepository) FindByID(_ context.Context, id uuid.UUID) (domain.Category, error) {
	args := m.Called(id)
	return args.Get(0).(domain.Category), args.Error(1)
}

func (m *MockCategoryRepository) Update(_ context.Context, id uuid.UUID, category domain.Category) (domain.Category, error) {
	args := m.Called(id, category)
	return args.Get(0).(domain.Category), args.Error(1)
}

func (m *MockCategoryRepository) Delete(_ context.Context, id uuid.UUID) error {
	args := m.Called(id)
	return args.Error(0)
}

type MockEstimateRepository struct {
	mock.Mock
}

func (m *MockEstimateRepository) FindCategoriesByMonth(_ context.Context, month int, year int) ([]domain.EstimateCategories, error) {
	args := m.Called(month, year)
	return args.Get(0).([]domain.EstimateCategories), args.Error(1)
}

func (m *MockEstimateRepository) FindSubcategoriesByMonth(_ context.Context, month int, year int) ([]domain.EstimateSubCategories, error) {
	args := m.Called(month, year)
	return args.Get(0).([]domain.EstimateSubCategories), args.Error(1)
}

func (m *MockEstimateRepository) FindCategoryByID(_ context.Context, id uuid.UUID) (domain.EstimateCategories, error) {
	args := m.Called(id)
	return args.Get(0).(domain.EstimateCategories), args.Error(1)
}

func (m *MockEstimateRepository) FindSubCategoryByID(_ context.Context, id uuid.UUID) (domain.EstimateSubCategories, error) {
	args := m.Called(id)
	return args.Get(0).(domain.EstimateSubCategories), args.Error(1)
}

func (m *MockEstimateRepository) AddEstimateCategory(_ context.Context, category domain.EstimateCategories) (domain.EstimateCategories, error) {
	args := m.Called(category)
	return args.Get(0).(domain.EstimateCategories), args.Error(1)
}

func (m *MockEstimateRepository) AddEstimateSubCategory(_ context.Context, subEstimate domain.EstimateSubCategories) (domain.EstimateSubCategories, error) {
	args := m.Called(subEstimate)
	return args.Get(0).(domain.EstimateSubCategories), args.Error(1)
}

func (m *MockEstimateRepository) UpdateEstimateCategoryAmount(_ context.Context, id *uuid.UUID, amount float64) (domain.EstimateCategories, error) {
	args := m.Called(id, amount)
	return args.Get(0).(domain.EstimateCategories), args.Error(1)
}

func (m *MockEstimateRepository) UpdateEstimateSubCategoryAmount(_ context.Context, id *uuid.UUID, amount float64) (domain.EstimateSubCategories, error) {
	args := m.Called(id, amount)
	return args.Get(0).(domain.EstimateSubCategories), args.Error(1)
}

func (m *MockEstimateRepository) DeleteEstimateCategory(_ context.Context, id *uuid.UUID) error {
	args := m.Called(id)
	return args.Error(0)
}

func (m *MockEstimateRepository) DeleteEstimateSubCategory(_ context.Context, id *uuid.UUID) error {
	args := m.Called(id)
	return args.Error(0)
}
