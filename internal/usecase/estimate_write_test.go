package usecase_test

import (
	"context"
	"personal-finance/internal/domain/money"
	"testing"

	"personal-finance/internal/domain"
	"personal-finance/internal/usecase"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestEstimate_AddEstimateCategory(t *testing.T) {
	type (
		input struct {
			category domain.EstimateCategories
		}
		expected struct {
			amount money.Cents
			err    error
		}
	)

	categoryID := uuid.MustParse("33333333-0000-0000-0000-000000000001")

	tests := map[string]struct {
		// input
		input input
		// mocks
		mockSetup func(mockRepo *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository)
		// expected
		expected expected
	}{
		"should force amount negative when category is an expense": {
			input: input{category: domain.EstimateCategories{CategoryID: &categoryID, Amount: 100000}},
			mockSetup: func(mockRepo *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository) {
				mockCategoryRepo.On("FindByID", categoryID).Return(domain.Category{ID: &categoryID, IsIncome: false}, nil)
				mockRepo.On("FindCategoriesByMonth", 0, 0).Return([]domain.EstimateCategories{}, nil)
				mockRepo.On("AddEstimateCategory", domain.EstimateCategories{CategoryID: &categoryID, Amount: -100000}).
					Return(domain.EstimateCategories{CategoryID: &categoryID, Amount: -100000}, nil)
			},
			expected: expected{amount: -100000, err: nil},
		},
		"should force amount positive when category is income": {
			input: input{category: domain.EstimateCategories{CategoryID: &categoryID, Amount: -500000}},
			mockSetup: func(mockRepo *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository) {
				mockCategoryRepo.On("FindByID", categoryID).Return(domain.Category{ID: &categoryID, IsIncome: true}, nil)
				mockRepo.On("FindCategoriesByMonth", 0, 0).Return([]domain.EstimateCategories{}, nil)
				mockRepo.On("AddEstimateCategory", domain.EstimateCategories{CategoryID: &categoryID, Amount: 500000}).
					Return(domain.EstimateCategories{CategoryID: &categoryID, Amount: 500000}, nil)
			},
			expected: expected{amount: 500000, err: nil},
		},
		"should return conflict when the category already has an estimate in the month": {
			input: input{category: domain.EstimateCategories{CategoryID: &categoryID, Month: 3, Year: 2026, Amount: 100000}},
			mockSetup: func(mockRepo *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository) {
				mockCategoryRepo.On("FindByID", categoryID).Return(domain.Category{ID: &categoryID, IsIncome: false}, nil)
				mockRepo.On("FindCategoriesByMonth", 3, 2026).Return([]domain.EstimateCategories{{CategoryID: &categoryID}}, nil)
			},
			expected: expected{amount: 0, err: domain.ErrConflict},
		},
		"should return error when category_id is missing": {
			input:     input{category: domain.EstimateCategories{Amount: 100000}},
			mockSetup: func(_ *usecase.MockEstimateRepository, _ *usecase.MockCategoryRepository) {},
			expected:  expected{amount: 0, err: domain.ErrInvalidInput},
		},
		"should return error when category is not found": {
			input: input{category: domain.EstimateCategories{CategoryID: &categoryID, Amount: 100000}},
			mockSetup: func(_ *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository) {
				mockCategoryRepo.On("FindByID", categoryID).Return(domain.Category{}, assert.AnError)
			},
			expected: expected{amount: 0, err: assert.AnError},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				mockRepo         = &usecase.MockEstimateRepository{}
				mockCategoryRepo = &usecase.MockCategoryRepository{}
				mockSubCatRepo   = &usecase.MockSubCategory{}
				mockMovRepo      = &usecase.MockMovementRepository{}
				mockInvoiceUC    = &usecase.MockInvoice{}
				mockTxManager    = &usecase.MockTransactionManager{}
				svc              = usecase.NewEstimate(mockRepo, mockCategoryRepo, mockSubCatRepo, mockMovRepo, mockInvoiceUC, mockTxManager)
			)
			defer mockRepo.AssertExpectations(t)
			defer mockCategoryRepo.AssertExpectations(t)
			tc.mockSetup(mockRepo, mockCategoryRepo)

			// Act
			result, err := svc.AddEstimateCategory(context.Background(), tc.input.category)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.amount, result.Amount)
		})
	}
}

func TestEstimate_UpdateEstimateCategoryAmount(t *testing.T) {
	type (
		input struct {
			id     uuid.UUID
			amount money.Cents
		}
		expected struct {
			amount money.Cents
			err    error
		}
	)

	estimateID := uuid.MustParse("33333333-0000-0000-0000-000000000002")
	categoryID := uuid.MustParse("33333333-0000-0000-0000-000000000003")

	tests := map[string]struct {
		// input
		input input
		// mocks
		mockSetup func(mockRepo *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository)
		// expected
		expected expected
	}{
		"should force amount negative when category is an expense": {
			input: input{id: estimateID, amount: 80000},
			mockSetup: func(mockRepo *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository) {
				mockRepo.On("FindCategoryByID", estimateID).Return(domain.EstimateCategories{ID: &estimateID, CategoryID: &categoryID}, nil)
				mockCategoryRepo.On("FindByID", categoryID).Return(domain.Category{ID: &categoryID, IsIncome: false}, nil)
				mockRepo.On("UpdateEstimateCategoryAmount", &estimateID, money.Cents(-80000)).
					Return(domain.EstimateCategories{ID: &estimateID, Amount: -80000}, nil)
			},
			expected: expected{amount: -80000, err: nil},
		},
		"should force amount positive when category is income": {
			input: input{id: estimateID, amount: -400000},
			mockSetup: func(mockRepo *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository) {
				mockRepo.On("FindCategoryByID", estimateID).Return(domain.EstimateCategories{ID: &estimateID, CategoryID: &categoryID}, nil)
				mockCategoryRepo.On("FindByID", categoryID).Return(domain.Category{ID: &categoryID, IsIncome: true}, nil)
				mockRepo.On("UpdateEstimateCategoryAmount", &estimateID, money.Cents(400000)).
					Return(domain.EstimateCategories{ID: &estimateID, Amount: 400000}, nil)
			},
			expected: expected{amount: 400000, err: nil},
		},
		"should return error when estimate category is not found": {
			input: input{id: estimateID, amount: 80000},
			mockSetup: func(mockRepo *usecase.MockEstimateRepository, _ *usecase.MockCategoryRepository) {
				mockRepo.On("FindCategoryByID", estimateID).Return(domain.EstimateCategories{}, assert.AnError)
			},
			expected: expected{amount: 0, err: assert.AnError},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				mockRepo         = &usecase.MockEstimateRepository{}
				mockCategoryRepo = &usecase.MockCategoryRepository{}
				mockSubCatRepo   = &usecase.MockSubCategory{}
				mockMovRepo      = &usecase.MockMovementRepository{}
				mockInvoiceUC    = &usecase.MockInvoice{}
				mockTxManager    = &usecase.MockTransactionManager{}
				svc              = usecase.NewEstimate(mockRepo, mockCategoryRepo, mockSubCatRepo, mockMovRepo, mockInvoiceUC, mockTxManager)
			)
			defer mockRepo.AssertExpectations(t)
			defer mockCategoryRepo.AssertExpectations(t)
			tc.mockSetup(mockRepo, mockCategoryRepo)

			// Act
			result, err := svc.UpdateEstimateCategoryAmount(context.Background(), &tc.input.id, tc.input.amount)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.amount, result.Amount)
		})
	}
}

func TestEstimate_AddEstimateSubCategory(t *testing.T) {
	type (
		input struct {
			subEstimate domain.EstimateSubCategories
		}
		expected struct {
			amount money.Cents
			err    error
		}
	)

	subCategoryID := uuid.MustParse("33333333-0000-0000-0000-000000000004")
	categoryID := uuid.MustParse("33333333-0000-0000-0000-000000000005")

	otherSubCategoryID := uuid.MustParse("33333333-0000-0000-0000-000000000009")
	otherCategoryID := uuid.MustParse("33333333-0000-0000-0000-000000000010")
	estimateID := uuid.MustParse("33333333-0000-0000-0000-000000000011")
	subEstimate := domain.EstimateSubCategories{SubCategoryID: &subCategoryID, EstimateCategoryID: &estimateID, Month: 3, Year: 2026, Amount: 30000}
	saved := subEstimate
	saved.Amount = -30000
	planned := []domain.EstimateSubCategories{{SubCategoryID: &otherSubCategoryID, EstimateCategoryID: &estimateID, Amount: -50000}}

	tests := map[string]struct {
		// input
		input input
		// mocks
		mockSetup func(mockRepo *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository, mockSubCatRepo *usecase.MockSubCategory)
		// expected
		expected expected
	}{
		"should force amount negative and keep the category amount when the sum fits": {
			input: input{subEstimate: subEstimate},
			mockSetup: func(mockRepo *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository, mockSubCatRepo *usecase.MockSubCategory) {
				mockSubCatRepo.On("FindByID", subCategoryID).Return(domain.SubCategory{ID: &subCategoryID, CategoryID: &categoryID}, nil)
				mockCategoryRepo.On("FindByID", categoryID).Return(domain.Category{ID: &categoryID, IsIncome: false}, nil)
				mockRepo.On("FindCategoryByID", estimateID).Return(domain.EstimateCategories{ID: &estimateID, CategoryID: &categoryID, Amount: -80000}, nil)
				mockRepo.On("FindSubcategoriesByMonth", 3, 2026).Return(planned, nil)
				mockRepo.On("AddEstimateSubCategory", saved).Return(saved, nil)
			},
			expected: expected{amount: -30000, err: nil},
		},
		"should raise the category amount when the sum exceeds it": {
			input: input{subEstimate: subEstimate},
			mockSetup: func(mockRepo *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository, mockSubCatRepo *usecase.MockSubCategory) {
				mockSubCatRepo.On("FindByID", subCategoryID).Return(domain.SubCategory{ID: &subCategoryID, CategoryID: &categoryID}, nil)
				mockCategoryRepo.On("FindByID", categoryID).Return(domain.Category{ID: &categoryID, IsIncome: false}, nil)
				mockRepo.On("FindCategoryByID", estimateID).Return(domain.EstimateCategories{ID: &estimateID, CategoryID: &categoryID, Amount: -60000}, nil)
				mockRepo.On("FindSubcategoriesByMonth", 3, 2026).Return(planned, nil)
				mockRepo.On("UpdateEstimateCategoryAmount", &estimateID, money.Cents(-80000)).Return(domain.EstimateCategories{}, nil)
				mockRepo.On("AddEstimateSubCategory", saved).Return(saved, nil)
			},
			expected: expected{amount: -30000, err: nil},
		},
		"should return conflict when the sub category already has an estimate in the month": {
			input: input{subEstimate: subEstimate},
			mockSetup: func(mockRepo *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository, mockSubCatRepo *usecase.MockSubCategory) {
				mockSubCatRepo.On("FindByID", subCategoryID).Return(domain.SubCategory{ID: &subCategoryID, CategoryID: &categoryID}, nil)
				mockCategoryRepo.On("FindByID", categoryID).Return(domain.Category{ID: &categoryID, IsIncome: false}, nil)
				mockRepo.On("FindCategoryByID", estimateID).Return(domain.EstimateCategories{ID: &estimateID, CategoryID: &categoryID, Amount: -60000}, nil)
				mockRepo.On("FindSubcategoriesByMonth", 3, 2026).Return([]domain.EstimateSubCategories{saved}, nil)
			},
			expected: expected{amount: 0, err: domain.ErrConflict},
		},
		"should return invalid input when the sub category belongs to another category": {
			input: input{subEstimate: subEstimate},
			mockSetup: func(mockRepo *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository, mockSubCatRepo *usecase.MockSubCategory) {
				mockSubCatRepo.On("FindByID", subCategoryID).Return(domain.SubCategory{ID: &subCategoryID, CategoryID: &categoryID}, nil)
				mockCategoryRepo.On("FindByID", categoryID).Return(domain.Category{ID: &categoryID, IsIncome: false}, nil)
				mockRepo.On("FindCategoryByID", estimateID).Return(domain.EstimateCategories{ID: &estimateID, CategoryID: &otherCategoryID}, nil)
			},
			expected: expected{amount: 0, err: domain.ErrInvalidInput},
		},
		"should return error when sub_category_id is missing": {
			input: input{subEstimate: domain.EstimateSubCategories{EstimateCategoryID: &estimateID, Amount: 30000}},
			mockSetup: func(_ *usecase.MockEstimateRepository, _ *usecase.MockCategoryRepository, _ *usecase.MockSubCategory) {
			},
			expected: expected{amount: 0, err: domain.ErrInvalidInput},
		},
		"should return error when estimate_category_id is missing": {
			input: input{subEstimate: domain.EstimateSubCategories{SubCategoryID: &subCategoryID, Amount: 30000}},
			mockSetup: func(_ *usecase.MockEstimateRepository, _ *usecase.MockCategoryRepository, _ *usecase.MockSubCategory) {
			},
			expected: expected{amount: 0, err: domain.ErrInvalidInput},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				mockRepo         = &usecase.MockEstimateRepository{}
				mockCategoryRepo = &usecase.MockCategoryRepository{}
				mockSubCatRepo   = &usecase.MockSubCategory{}
				mockMovRepo      = &usecase.MockMovementRepository{}
				mockInvoiceUC    = &usecase.MockInvoice{}
				mockTxManager    = &usecase.MockTransactionManager{}
				svc              = usecase.NewEstimate(mockRepo, mockCategoryRepo, mockSubCatRepo, mockMovRepo, mockInvoiceUC, mockTxManager)
			)
			defer mockRepo.AssertExpectations(t)
			defer mockCategoryRepo.AssertExpectations(t)
			defer mockSubCatRepo.AssertExpectations(t)
			mockTxManager.On("WithTransaction", mock.Anything).Return(nil).Maybe()
			tc.mockSetup(mockRepo, mockCategoryRepo, mockSubCatRepo)

			// Act
			result, err := svc.AddEstimateSubCategory(context.Background(), tc.input.subEstimate)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.amount, result.Amount)
		})
	}
}

func TestEstimate_UpdateEstimateSubCategoryAmount(t *testing.T) {
	type (
		input struct {
			id     uuid.UUID
			amount money.Cents
		}
		expected struct {
			amount money.Cents
			err    error
		}
	)

	subEstimateID := uuid.MustParse("33333333-0000-0000-0000-000000000006")
	subCategoryID := uuid.MustParse("33333333-0000-0000-0000-000000000007")
	categoryID := uuid.MustParse("33333333-0000-0000-0000-000000000008")

	estimateID := uuid.MustParse("33333333-0000-0000-0000-000000000012")
	existing := domain.EstimateSubCategories{ID: &subEstimateID, SubCategoryID: &subCategoryID, EstimateCategoryID: &estimateID, Month: 3, Year: 2026, Amount: 10000}

	tests := map[string]struct {
		// input
		input input
		// mocks
		mockSetup func(mockRepo *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository, mockSubCatRepo *usecase.MockSubCategory)
		// expected
		expected expected
	}{
		"should force amount positive and keep the category amount when the sum fits": {
			input: input{id: subEstimateID, amount: -15000},
			mockSetup: func(mockRepo *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository, mockSubCatRepo *usecase.MockSubCategory) {
				mockRepo.On("FindSubCategoryByID", subEstimateID).Return(existing, nil)
				mockSubCatRepo.On("FindByID", subCategoryID).Return(domain.SubCategory{ID: &subCategoryID, CategoryID: &categoryID}, nil)
				mockCategoryRepo.On("FindByID", categoryID).Return(domain.Category{ID: &categoryID, IsIncome: true}, nil)
				mockRepo.On("FindCategoryByID", estimateID).Return(domain.EstimateCategories{ID: &estimateID, Amount: 20000}, nil)
				mockRepo.On("FindSubcategoriesByMonth", 3, 2026).Return([]domain.EstimateSubCategories{existing}, nil)
				mockRepo.On("UpdateEstimateSubCategoryAmount", &subEstimateID, money.Cents(15000)).
					Return(domain.EstimateSubCategories{ID: &subEstimateID, Amount: 15000}, nil)
			},
			expected: expected{amount: 15000, err: nil},
		},
		"should raise the category amount when the new sum exceeds it": {
			input: input{id: subEstimateID, amount: 25000},
			mockSetup: func(mockRepo *usecase.MockEstimateRepository, mockCategoryRepo *usecase.MockCategoryRepository, mockSubCatRepo *usecase.MockSubCategory) {
				mockRepo.On("FindSubCategoryByID", subEstimateID).Return(existing, nil)
				mockSubCatRepo.On("FindByID", subCategoryID).Return(domain.SubCategory{ID: &subCategoryID, CategoryID: &categoryID}, nil)
				mockCategoryRepo.On("FindByID", categoryID).Return(domain.Category{ID: &categoryID, IsIncome: true}, nil)
				mockRepo.On("FindCategoryByID", estimateID).Return(domain.EstimateCategories{ID: &estimateID, Amount: 20000}, nil)
				mockRepo.On("FindSubcategoriesByMonth", 3, 2026).Return([]domain.EstimateSubCategories{existing}, nil)
				mockRepo.On("UpdateEstimateCategoryAmount", &estimateID, money.Cents(25000)).Return(domain.EstimateCategories{}, nil)
				mockRepo.On("UpdateEstimateSubCategoryAmount", &subEstimateID, money.Cents(25000)).
					Return(domain.EstimateSubCategories{ID: &subEstimateID, Amount: 25000}, nil)
			},
			expected: expected{amount: 25000, err: nil},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				mockRepo         = &usecase.MockEstimateRepository{}
				mockCategoryRepo = &usecase.MockCategoryRepository{}
				mockSubCatRepo   = &usecase.MockSubCategory{}
				mockMovRepo      = &usecase.MockMovementRepository{}
				mockInvoiceUC    = &usecase.MockInvoice{}
				mockTxManager    = &usecase.MockTransactionManager{}
				svc              = usecase.NewEstimate(mockRepo, mockCategoryRepo, mockSubCatRepo, mockMovRepo, mockInvoiceUC, mockTxManager)
			)
			defer mockRepo.AssertExpectations(t)
			defer mockCategoryRepo.AssertExpectations(t)
			defer mockSubCatRepo.AssertExpectations(t)
			mockTxManager.On("WithTransaction", mock.Anything).Return(nil).Maybe()
			tc.mockSetup(mockRepo, mockCategoryRepo, mockSubCatRepo)

			// Act
			result, err := svc.UpdateEstimateSubCategoryAmount(context.Background(), &tc.input.id, tc.input.amount)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.amount, result.Amount)
		})
	}
}
