package repository

import (
	"context"
	"fmt"
	"personal-finance/internal/domain/money"
	"testing"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/domain/fixture"
	"personal-finance/internal/plataform/authentication"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupTestDB() *gorm.DB {
	db, _ := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	_ = db.AutoMigrate(&MovementDB{}, &WalletDB{}, &CategoryDB{}, &SubCategoryDB{}, &RecurrentMovementDB{})

	return db
}

func createTestContext() context.Context {
	return context.WithValue(context.Background(), authentication.UserID, "user-test-id")
}

func TestMovementRepository_Add(t *testing.T) {
	tests := map[string]struct {
		prepareDB        func() *MovementRepository
		input            domain.Movement
		inputTx          func(repository *MovementRepository) *gorm.DB
		expectedErr      error
		expectedMovement domain.Movement
	}{
		"should add movement successfully": {
			prepareDB: func() *MovementRepository {
				db := setupTestDB()
				return NewMovementRepository(db)
			},
			input: fixture.MovementMock(),
			inputTx: func(repository *MovementRepository) *gorm.DB {
				tx := repository.db.Begin()
				return tx
			},
			expectedMovement: fixture.MovementMock(
				fixture.WithMovementUserID("user-test-id"),
			),
			expectedErr: nil,
		},
		"should fail when adding movement with database error": {
			prepareDB: func() *MovementRepository {
				db := setupTestDB()
				_ = db.Callback().Create().Before("gorm:create").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				return NewMovementRepository(db)
			},
			input: fixture.MovementMock(),
			inputTx: func(repository *MovementRepository) *gorm.DB {
				tx := repository.db.Begin()
				return tx
			},
			expectedMovement: domain.Movement{},
			expectedErr:      fmt.Errorf("error creating movement: %w: %s", ErrDatabaseError, assert.AnError.Error()),
		},
		"should add movement with external transaction": {
			prepareDB: func() *MovementRepository {
				db := setupTestDB()
				return NewMovementRepository(db)
			},
			input: fixture.MovementMock(
				fixture.WithMovementDescription("Test movement with external transaction"),
				fixture.AsMovementIncome(20000),
			),
			inputTx: func(repository *MovementRepository) *gorm.DB {
				return nil
			},
			expectedMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Test movement with external transaction"),
				fixture.AsMovementIncome(20000),
			),
			expectedErr: nil,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			repo := tc.prepareDB()
			tx := tc.inputTx(repo)
			ctx := createTestContext()
			defer func() {
				if tx != nil {
					tx.Rollback()
				}
			}()

			result, err := repo.Add(ctx, tx, tc.input)

			assert.Equal(t, tc.expectedMovement.Description, result.Description)
			assert.Equal(t, tc.expectedMovement.Amount, result.Amount)
			assert.Equal(t, tc.expectedMovement.UserID, result.UserID)
			assert.Equal(t, tc.expectedErr, err)
		})
	}
}

func TestMovementRepository_FindByID(t *testing.T) {
	tests := map[string]struct {
		prepareDB        func(ctx context.Context) (*MovementRepository, uuid.UUID)
		expectedErr      error
		expectedMovement domain.Movement
	}{
		"should find movement by ID": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID) {
				db := setupTestDB()
				repo := NewMovementRepository(db)

				movement := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
				)
				dbMovement := FromMovementDomain(movement)

				db.WithContext(ctx).Create(&dbMovement)

				return repo, *movement.ID
			},
			expectedErr: nil,
			expectedMovement: fixture.MovementMock(
				fixture.WithMovementUserID("user-test-id"),
			),
		},
		"should return error when movement not found": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID) {
				db := setupTestDB()
				repo := NewMovementRepository(db)

				return repo, uuid.New()
			},
			expectedErr:      fmt.Errorf("error finding movement: %w: %s", ErrMovementNotFound, gorm.ErrRecordNotFound.Error()),
			expectedMovement: domain.Movement{},
		},
		"should return error when database fails": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID) {
				db := setupTestDB()
				_ = db.Callback().Query().Before("gorm:query").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				repo := NewMovementRepository(db)

				return repo, uuid.New()
			},
			expectedErr:      fmt.Errorf("error finding movement: %w: %s", ErrDatabaseError, assert.AnError.Error()),
			expectedMovement: domain.Movement{},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := createTestContext()
			repo, id := tc.prepareDB(ctx)

			// Act
			result, err := repo.FindByID(ctx, id)

			// Assert
			assert.Equal(t, tc.expectedMovement.ID, result.ID)
			assert.Equal(t, tc.expectedMovement.Description, result.Description)
			assert.Equal(t, tc.expectedMovement.Amount, result.Amount)
			assert.Equal(t, tc.expectedErr, err)
		})
	}
}

func TestMovementRepository_FindByPeriod(t *testing.T) {
	tests := map[string]struct {
		prepareDB     func(ctx context.Context) (*MovementRepository, domain.Period)
		expectedErr   error
		expectedCount int
	}{
		"should find movements by period": {
			prepareDB: func(ctx context.Context) (*MovementRepository, domain.Period) {
				db := setupTestDB()
				repo := NewMovementRepository(db)

				now := time.Now()
				yesterday := now.AddDate(0, 0, -1)
				tomorrow := now.AddDate(0, 0, 1)

				// Create 3 movements with different dates
				movement1 := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementDate(yesterday),
				)
				movement2 := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementDate(now),
					fixture.WithMovementID(uuid.New()),
				)
				movement3 := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementDate(tomorrow),
					fixture.WithMovementID(uuid.New()),
				)

				dbMovement1 := FromMovementDomain(movement1)
				dbMovement2 := FromMovementDomain(movement2)
				dbMovement3 := FromMovementDomain(movement3)

				db.WithContext(ctx).Create(&dbMovement1)
				db.WithContext(ctx).Create(&dbMovement2)
				db.WithContext(ctx).Create(&dbMovement3)

				period := domain.Period{
					From: yesterday,
					To:   now,
				}
				return repo, period
			},
			expectedErr:   nil,
			expectedCount: 2,
		},
		"should return empty list when no movements found in period": {
			prepareDB: func(ctx context.Context) (*MovementRepository, domain.Period) {
				db := setupTestDB()
				repo := NewMovementRepository(db)

				now := time.Now()
				pastPeriod := domain.Period{
					From: now.AddDate(0, -1, 0),
					To:   now.AddDate(0, -1, 5),
				}

				return repo, pastPeriod
			},
			expectedErr:   nil,
			expectedCount: 0,
		},
		"should return error when database fails": {
			prepareDB: func(ctx context.Context) (*MovementRepository, domain.Period) {
				db := setupTestDB()
				_ = db.Callback().Query().Before("gorm:query").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				repo := NewMovementRepository(db)

				now := time.Now()
				period := domain.Period{
					From: now.AddDate(0, 0, -1),
					To:   now,
				}

				return repo, period
			},
			expectedErr:   fmt.Errorf("error finding movements by period: %w: %s", ErrDatabaseError, assert.AnError.Error()),
			expectedCount: 0,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := createTestContext()
			repo, period := tc.prepareDB(ctx)

			// Act
			results, err := repo.FindByPeriod(ctx, period)

			// Assert
			assert.Equal(t, tc.expectedCount, len(results))
			assert.Equal(t, tc.expectedErr, err)
		})
	}
}

func TestMovementRepository_UpdateIsPaid(t *testing.T) {
	tests := map[string]struct {
		prepareDB        func(ctx context.Context) (*MovementRepository, uuid.UUID, domain.Movement)
		inputTx          func(repository *MovementRepository) *gorm.DB
		updateMovement   domain.Movement
		expectedErr      error
		expectedMovement domain.Movement
	}{
		"should update movement is_paid successfully with local transaction": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID, domain.Movement) {
				db := setupTestDB()
				repo := NewMovementRepository(db)

				original := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementIsPaid(false),
				)
				dbMovement := FromMovementDomain(original)
				db.WithContext(ctx).Create(&dbMovement)

				return repo, *original.ID, original
			},
			inputTx: func(repository *MovementRepository) *gorm.DB {
				return nil
			},
			updateMovement: fixture.MovementMock(
				fixture.WithMovementIsPaid(true),
			),
			expectedErr: nil,
			expectedMovement: fixture.MovementMock(
				fixture.WithMovementUserID("user-test-id"),
				fixture.WithMovementIsPaid(true),
			),
		},
		"should update movement is_paid successfully with external transaction": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID, domain.Movement) {
				db := setupTestDB()
				repo := NewMovementRepository(db)

				original := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementIsPaid(true),
				)
				dbMovement := FromMovementDomain(original)
				db.WithContext(ctx).Create(&dbMovement)

				return repo, *original.ID, original
			},
			inputTx: func(repository *MovementRepository) *gorm.DB {
				return repository.db.Begin()
			},
			updateMovement: fixture.MovementMock(
				fixture.WithMovementIsPaid(false),
			),
			expectedErr: nil,
			expectedMovement: fixture.MovementMock(
				fixture.WithMovementUserID("user-test-id"),
				fixture.WithMovementIsPaid(false),
			),
		},
		"should return error when movement not found": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID, domain.Movement) {
				db := setupTestDB()
				repo := NewMovementRepository(db)

				return repo, uuid.New(), domain.Movement{}
			},
			inputTx: func(repository *MovementRepository) *gorm.DB {
				return nil
			},
			updateMovement: fixture.MovementMock(
				fixture.WithMovementIsPaid(true),
			),
			expectedErr:      fmt.Errorf("error updating movement: %w", ErrMovementNotFound),
			expectedMovement: domain.Movement{},
		},
		"should return error when database fails": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID, domain.Movement) {
				db := setupTestDB()
				_ = db.Callback().Update().Before("gorm:update").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				repo := NewMovementRepository(db)

				original := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementIsPaid(false),
				)
				dbMovement := FromMovementDomain(original)
				db.WithContext(ctx).Create(&dbMovement)

				return repo, *original.ID, original
			},
			inputTx: func(repository *MovementRepository) *gorm.DB {
				return nil
			},
			updateMovement: fixture.MovementMock(
				fixture.WithMovementIsPaid(true),
			),
			expectedErr:      fmt.Errorf("error updating movement: %w: %s", ErrDatabaseError, assert.AnError.Error()),
			expectedMovement: domain.Movement{},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := createTestContext()
			repo, id, _ := tc.prepareDB(ctx)
			tx := tc.inputTx(repo)
			defer func() {
				if tx != nil {
					tx.Rollback()
				}
			}()

			result, err := repo.UpdateIsPaid(ctx, tx, id, tc.updateMovement)

			assert.Equal(t, tc.expectedMovement.Description, result.Description)
			assert.Equal(t, tc.expectedMovement.Amount, result.Amount)
			assert.Equal(t, tc.expectedMovement.UserID, result.UserID)
			assert.Equal(t, tc.expectedMovement.IsPaid, result.IsPaid)
			assert.Equal(t, tc.expectedErr, err)
		})
	}
}

func TestMovementRepository_UpdateOne(t *testing.T) {
	tests := map[string]struct {
		prepareDB        func(ctx context.Context) (*MovementRepository, uuid.UUID, domain.Movement)
		inputTx          func(repository *MovementRepository) *gorm.DB
		updateMovement   domain.Movement
		expectedErr      error
		expectedMovement domain.Movement
	}{
		"should update movement successfully with local transaction": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID, domain.Movement) {
				db := setupTestDB()
				repo := NewMovementRepository(db)

				original := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementDescription("Original Description"),
					fixture.AsMovementExpense(10000),
				)
				dbMovement := FromMovementDomain(original)
				db.WithContext(ctx).Create(&dbMovement)

				return repo, *original.ID, original
			},
			inputTx: func(repository *MovementRepository) *gorm.DB {
				return nil
			},
			updateMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Updated Description"),
				fixture.AsMovementExpense(20000),
			),
			expectedErr: nil,
			expectedMovement: fixture.MovementMock(
				fixture.WithMovementUserID("user-test-id"),
				fixture.WithMovementDescription("Updated Description"),
				fixture.AsMovementExpense(20000),
			),
		},
		"should update movement successfully with external transaction": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID, domain.Movement) {
				db := setupTestDB()
				repo := NewMovementRepository(db)

				original := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementDescription("Original Description"),
					fixture.AsMovementExpense(10000),
				)
				dbMovement := FromMovementDomain(original)
				db.WithContext(ctx).Create(&dbMovement)

				dbModel := MovementDB{}
				db.First(&dbModel, fmt.Sprintf("%s.id = ?", "movements"), uuid.MustParse("11111111-1111-1111-1111-111111111111"))
				return repo, *original.ID, original
			},
			inputTx: func(repository *MovementRepository) *gorm.DB {
				return repository.db.Begin()
			},
			updateMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Updated Description"),
				fixture.AsMovementExpense(30000),
			),
			expectedErr: nil,
			expectedMovement: fixture.MovementMock(
				fixture.WithMovementUserID("user-test-id"),
				fixture.WithMovementDescription("Updated Description"),
				fixture.AsMovementExpense(30000),
			),
		},
		"should return error when movement not found": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID, domain.Movement) {
				db := setupTestDB()
				repo := NewMovementRepository(db)

				return repo, uuid.New(), domain.Movement{}
			},
			inputTx: func(repository *MovementRepository) *gorm.DB {
				return nil
			},
			updateMovement:   fixture.MovementMock(),
			expectedErr:      fmt.Errorf("error updating movement: %w", ErrMovementNotFound),
			expectedMovement: domain.Movement{},
		},
		"should return error when database fails": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID, domain.Movement) {
				db := setupTestDB()
				_ = db.Callback().Update().Before("gorm:update").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				repo := NewMovementRepository(db)

				original := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
				)
				dbMovement := FromMovementDomain(original)
				db.WithContext(ctx).Create(&dbMovement)

				return repo, *original.ID, original
			},
			inputTx: func(repository *MovementRepository) *gorm.DB {
				return nil
			},
			updateMovement: fixture.MovementMock(
				fixture.WithMovementDescription("Updated Description"),
			),
			expectedErr:      fmt.Errorf("error updating movement: %w: %s", ErrDatabaseError, assert.AnError.Error()),
			expectedMovement: domain.Movement{},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := createTestContext()
			repo, id, _ := tc.prepareDB(ctx)
			tx := tc.inputTx(repo)
			defer func() {
				if tx != nil {
					tx.Rollback()
				}
			}()

			result, err := repo.Update(ctx, tx, id, tc.updateMovement)

			assert.Equal(t, tc.expectedMovement.Description, result.Description)
			assert.Equal(t, tc.expectedMovement.Amount, result.Amount)
			assert.Equal(t, tc.expectedMovement.UserID, result.UserID)
			assert.Equal(t, tc.expectedErr, err)
		})
	}
}

func TestMovementRepository_Delete(t *testing.T) {
	tests := map[string]struct {
		prepareDB   func(ctx context.Context) (*MovementRepository, uuid.UUID)
		inputTx     func(repository *MovementRepository) *gorm.DB
		expectedErr error
	}{
		"should delete movement successfully with local transaction": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID) {
				db := setupTestDB()
				repo := NewMovementRepository(db)

				movement := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementDescription("Movement to delete"),
				)
				dbMovement := FromMovementDomain(movement)
				db.WithContext(ctx).Create(&dbMovement)

				return repo, *movement.ID
			},
			inputTx: func(repository *MovementRepository) *gorm.DB {
				return nil
			},
			expectedErr: nil,
		},
		"should delete movement successfully with external transaction": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID) {
				db := setupTestDB()
				repo := NewMovementRepository(db)

				movement := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementDescription("Movement to delete with tx"),
				)
				dbMovement := FromMovementDomain(movement)
				db.WithContext(ctx).Create(&dbMovement)

				return repo, *movement.ID
			},
			inputTx: func(repository *MovementRepository) *gorm.DB {
				return repository.db.Begin()
			},
			expectedErr: nil,
		},
		"should return error when movement not found": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID) {
				db := setupTestDB()
				repo := NewMovementRepository(db)

				return repo, uuid.New()
			},
			inputTx: func(repository *MovementRepository) *gorm.DB {
				return nil
			},
			expectedErr: fmt.Errorf("error deleting movement: %w", ErrMovementNotFound),
		},
		"should not delete movement from different user": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID) {
				db := setupTestDB()
				repo := NewMovementRepository(db)

				otherUserCtx := context.WithValue(context.Background(), authentication.UserID, "other-user-id")
				movement := fixture.MovementMock(
					fixture.WithMovementUserID("other-user-id"),
					fixture.WithMovementDescription("Movement from other user"),
				)
				dbMovement := FromMovementDomain(movement)
				db.WithContext(otherUserCtx).Create(&dbMovement)

				return repo, *movement.ID
			},
			inputTx: func(repository *MovementRepository) *gorm.DB {
				return nil
			},
			expectedErr: fmt.Errorf("error deleting movement: %w", ErrMovementNotFound),
		},
		"should return error when database fails": {
			prepareDB: func(ctx context.Context) (*MovementRepository, uuid.UUID) {
				db := setupTestDB()
				_ = db.Callback().Delete().Before("gorm:delete").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				repo := NewMovementRepository(db)

				movement := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementDescription("Movement with error"),
				)
				dbMovement := FromMovementDomain(movement)
				db.WithContext(ctx).Create(&dbMovement)

				return repo, *movement.ID
			},
			inputTx: func(repository *MovementRepository) *gorm.DB {
				return nil
			},
			expectedErr: fmt.Errorf("error deleting movement: %w: %s", ErrDatabaseError, assert.AnError.Error()),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := createTestContext()
			repo, id := tc.prepareDB(ctx)
			tx := tc.inputTx(repo)

			err := repo.Delete(ctx, tx, id)

			assert.Equal(t, tc.expectedErr, err)

			if tc.expectedErr == nil {
				if tx != nil {
					var count int64
					tx.Model(&MovementDB{}).Where("id = ? AND user_id = ?", id, "user-test-id").Count(&count)
					assert.Equal(t, int64(0), count)
					tx.Rollback()
				} else {
					_, findErr := repo.FindByID(ctx, id)
					assert.Error(t, findErr)
					assert.Contains(t, findErr.Error(), "movement not found")
				}
			} else {
				if tx != nil {
					tx.Rollback()
				}
			}
		})
	}
}

func TestMovementRepository_FindByInvoiceID(t *testing.T) {
	tests := map[string]struct {
		prepareDB         func() (*MovementRepository, uuid.UUID)
		expectedMovements int
		expectedErr       error
	}{
		"should find movements by invoice id successfully": {
			prepareDB: func() (*MovementRepository, uuid.UUID) {
				db := setupTestDB()
				repo := NewMovementRepository(db)
				ctx := createTestContext()

				invoiceID := uuid.New()

				movement1 := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementDescription("Compra 1"),
					fixture.AsMovementExpense(10000),
				)
				movement1.CreditCardInfo = &domain.CreditCardMovement{
					InvoiceID: &invoiceID,
				}
				dbMovement1 := FromMovementDomain(movement1)
				db.WithContext(ctx).Create(&dbMovement1)

				movement2 := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementDescription("Compra 2"),
					fixture.AsMovementExpense(20000),
				)
				movement2.ID = &[]uuid.UUID{uuid.New()}[0]
				movement2.CreditCardInfo = &domain.CreditCardMovement{
					InvoiceID: &invoiceID,
				}
				dbMovement2 := FromMovementDomain(movement2)
				db.WithContext(ctx).Create(&dbMovement2)

				movement3 := fixture.MovementMock(
					fixture.WithMovementUserID("other-user"),
					fixture.WithMovementDescription("Compra 3"),
					fixture.AsMovementExpense(30000),
				)
				movement3.ID = &[]uuid.UUID{uuid.New()}[0]
				movement3.CreditCardInfo = &domain.CreditCardMovement{
					InvoiceID: &invoiceID,
				}
				dbMovement3 := FromMovementDomain(movement3)
				db.WithContext(ctx).Create(&dbMovement3)

				otherInvoiceID := uuid.New()
				movement4 := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementDescription("Compra 4"),
					fixture.AsMovementExpense(40000),
				)
				movement4.ID = &[]uuid.UUID{uuid.New()}[0]
				movement4.CreditCardInfo = &domain.CreditCardMovement{
					InvoiceID: &otherInvoiceID,
				}
				dbMovement4 := FromMovementDomain(movement4)
				db.WithContext(ctx).Create(&dbMovement4)

				return repo, invoiceID
			},
			expectedMovements: 2,
			expectedErr:       nil,
		},
		"should return empty list when no movements found for invoice": {
			prepareDB: func() (*MovementRepository, uuid.UUID) {
				db := setupTestDB()
				repo := NewMovementRepository(db)
				return repo, uuid.New()
			},
			expectedMovements: 0,
			expectedErr:       nil,
		},
		"should fail when database query fails": {
			prepareDB: func() (*MovementRepository, uuid.UUID) {
				db := setupTestDB()
				_ = db.Callback().Query().Before("gorm:query").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				repo := NewMovementRepository(db)
				return repo, uuid.New()
			},
			expectedMovements: 0,
			expectedErr:       fmt.Errorf("error finding movements by invoice id: %w: %s", ErrDatabaseError, assert.AnError.Error()),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			repo, invoiceID := tc.prepareDB()
			ctx := createTestContext()

			results, err := repo.FindByInvoiceID(ctx, invoiceID)

			assert.Equal(t, tc.expectedErr, err)
			if tc.expectedErr == nil {
				assert.Len(t, results, tc.expectedMovements)

				for _, movement := range results {
					if movement.CreditCardInfo.InvoiceID != nil {
						assert.Equal(t, invoiceID, *movement.CreditCardInfo.InvoiceID)
					}
					assert.Equal(t, "user-test-id", movement.UserID)
				}
			}
		})
	}
}

func TestMovementRepository_FindByInstallmentGroupFromNumber(t *testing.T) {
	tests := map[string]struct {
		prepareDB         func() (*MovementRepository, uuid.UUID, int)
		expectedMovements int
		expectedErr       error
	}{
		"should find installments from number successfully": {
			prepareDB: func() (*MovementRepository, uuid.UUID, int) {
				db := setupTestDB()
				repo := NewMovementRepository(db)
				ctx := createTestContext()

				groupID := uuid.New()

				// Criar 5 parcelas
				for i := 1; i <= 5; i++ {
					installmentNumber := i
					movement := fixture.MovementMock(
						fixture.WithMovementUserID("user-test-id"),
						fixture.WithMovementDescription(fmt.Sprintf("Parcela %d/5", i)),
						fixture.AsMovementExpense(10000),
						fixture.WithMovementInstallmentGroupID(&groupID),
					)
					movement.ID = &[]uuid.UUID{uuid.New()}[0]
					movement.CreditCardInfo.InstallmentNumber = &installmentNumber
					totalInstallments := 5
					movement.CreditCardInfo.TotalInstallments = &totalInstallments

					dbMovement := FromMovementDomain(movement)
					db.WithContext(ctx).Create(&dbMovement)
				}

				// Buscar a partir da parcela 3
				return repo, groupID, 3
			},
			expectedMovements: 3, // Parcelas 3, 4, 5
			expectedErr:       nil,
		},
		"should find all installments when from number is 1": {
			prepareDB: func() (*MovementRepository, uuid.UUID, int) {
				db := setupTestDB()
				repo := NewMovementRepository(db)
				ctx := createTestContext()

				groupID := uuid.New()

				for i := 1; i <= 3; i++ {
					installmentNumber := i
					movement := fixture.MovementMock(
						fixture.WithMovementUserID("user-test-id"),
						fixture.WithMovementDescription(fmt.Sprintf("Parcela %d/3", i)),
						fixture.AsMovementExpense(10000),
						fixture.WithMovementInstallmentGroupID(&groupID),
					)
					movement.ID = &[]uuid.UUID{uuid.New()}[0]
					movement.CreditCardInfo.InstallmentNumber = &installmentNumber
					totalInstallments := 3
					movement.CreditCardInfo.TotalInstallments = &totalInstallments

					dbMovement := FromMovementDomain(movement)
					db.WithContext(ctx).Create(&dbMovement)
				}

				return repo, groupID, 1
			},
			expectedMovements: 3,
			expectedErr:       nil,
		},
		"should not find installments from other users": {
			prepareDB: func() (*MovementRepository, uuid.UUID, int) {
				db := setupTestDB()
				repo := NewMovementRepository(db)

				groupID := uuid.New()

				// Criar parcelas para outro usuário
				for i := 1; i <= 3; i++ {
					installmentNumber := i
					movement := fixture.MovementMock(
						fixture.WithMovementUserID("other-user"),
						fixture.WithMovementDescription(fmt.Sprintf("Parcela %d/3", i)),
						fixture.AsMovementExpense(10000),
						fixture.WithMovementInstallmentGroupID(&groupID),
					)
					movement.ID = &[]uuid.UUID{uuid.New()}[0]
					movement.CreditCardInfo.InstallmentNumber = &installmentNumber
					totalInstallments := 3
					movement.CreditCardInfo.TotalInstallments = &totalInstallments

					dbMovement := FromMovementDomain(movement)
					db.WithContext(context.WithValue(context.Background(), authentication.UserID, "other-user")).Create(&dbMovement)
				}

				return repo, groupID, 1
			},
			expectedMovements: 0,
			expectedErr:       nil,
		},
		"should return empty list when no installments found": {
			prepareDB: func() (*MovementRepository, uuid.UUID, int) {
				db := setupTestDB()
				repo := NewMovementRepository(db)
				return repo, uuid.New(), 1
			},
			expectedMovements: 0,
			expectedErr:       nil,
		},
		"should order installments by number ascending": {
			prepareDB: func() (*MovementRepository, uuid.UUID, int) {
				db := setupTestDB()
				repo := NewMovementRepository(db)
				ctx := createTestContext()

				groupID := uuid.New()

				// Criar parcelas em ordem aleatória
				installmentNumbers := []int{3, 1, 5, 2, 4}
				for _, i := range installmentNumbers {
					installmentNumber := i
					movement := fixture.MovementMock(
						fixture.WithMovementUserID("user-test-id"),
						fixture.WithMovementDescription(fmt.Sprintf("Parcela %d/5", i)),
						fixture.AsMovementExpense(10000),
						fixture.WithMovementInstallmentGroupID(&groupID),
					)
					movement.ID = &[]uuid.UUID{uuid.New()}[0]
					movement.CreditCardInfo.InstallmentNumber = &installmentNumber
					totalInstallments := 5
					movement.CreditCardInfo.TotalInstallments = &totalInstallments

					dbMovement := FromMovementDomain(movement)
					db.WithContext(ctx).Create(&dbMovement)
				}

				return repo, groupID, 2
			},
			expectedMovements: 4, // Parcelas 2, 3, 4, 5
			expectedErr:       nil,
		},
		"should fail when database query fails": {
			prepareDB: func() (*MovementRepository, uuid.UUID, int) {
				db := setupTestDB()
				_ = db.Callback().Query().Before("gorm:query").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				repo := NewMovementRepository(db)
				return repo, uuid.New(), 1
			},
			expectedMovements: 0,
			expectedErr:       fmt.Errorf("error finding movements by installment group: %w: %s", ErrDatabaseError, assert.AnError.Error()),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			repo, groupID, fromNumber := tc.prepareDB()
			ctx := createTestContext()

			results, err := repo.FindByInstallmentGroupFromNumber(ctx, groupID, fromNumber)

			assert.Equal(t, tc.expectedErr, err)
			if tc.expectedErr == nil {
				assert.Len(t, results, tc.expectedMovements)

				// Verificar ordenação
				if len(results) > 1 {
					for i := 1; i < len(results); i++ {
						assert.True(t, *results[i-1].CreditCardInfo.InstallmentNumber < *results[i].CreditCardInfo.InstallmentNumber)
					}
				}

				// Verificar que todas as parcelas são >= fromNumber
				for _, movement := range results {
					assert.GreaterOrEqual(t, *movement.CreditCardInfo.InstallmentNumber, fromNumber)
					assert.Equal(t, groupID, *movement.CreditCardInfo.InstallmentGroupID)
					assert.Equal(t, "user-test-id", movement.UserID)
				}
			}
		})
	}
}

func TestMovementRepository_FindByInvoiceIDs(t *testing.T) {
	tests := map[string]struct {
		prepareDB         func() (*MovementRepository, []uuid.UUID)
		expectedMovements int
		expectedErr       error
	}{
		"should find movements of several invoices in a single query": {
			prepareDB: func() (*MovementRepository, []uuid.UUID) {
				db := setupTestDB()
				repo := NewMovementRepository(db)
				ctx := createTestContext()

				octoberInvoiceID := uuid.New()
				novemberInvoiceID := uuid.New()
				otherInvoiceID := uuid.New()

				for _, seed := range []struct {
					description string
					amount      money.Cents
					invoiceID   uuid.UUID
					typePayment domain.TypePayment
				}{
					{"Compra outubro", 10000, octoberInvoiceID, domain.TypePaymentCreditCard},
					{"Compra novembro", 20000, novemberInvoiceID, domain.TypePaymentCreditCard},
					{"Remanescente novembro", 5000, novemberInvoiceID, domain.TypePaymentInvoiceRemainder},
					{"Compra de outra fatura", 30000, otherInvoiceID, domain.TypePaymentCreditCard},
				} {
					movement := fixture.MovementMock(
						fixture.WithMovementUserID("user-test-id"),
						fixture.WithMovementDescription(seed.description),
						fixture.AsMovementExpense(seed.amount),
						fixture.WithMovementType(seed.typePayment),
					)
					movement.ID = &[]uuid.UUID{uuid.New()}[0]
					movement.CreditCardInfo = &domain.CreditCardMovement{InvoiceID: &[]uuid.UUID{seed.invoiceID}[0]}
					dbMovement := FromMovementDomain(movement)
					db.WithContext(ctx).Create(&dbMovement)
				}

				return repo, []uuid.UUID{octoberInvoiceID, novemberInvoiceID}
			},
			expectedMovements: 3,
			expectedErr:       nil,
		},
		"should leave the invoice_payment out, same cut as FindByInvoiceID": {
			prepareDB: func() (*MovementRepository, []uuid.UUID) {
				db := setupTestDB()
				repo := NewMovementRepository(db)
				ctx := createTestContext()

				invoiceID := uuid.New()

				purchase := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementDescription("Compra"),
					fixture.AsMovementExpense(30000),
					fixture.WithMovementType(domain.TypePaymentCreditCard),
				)
				purchase.CreditCardInfo = &domain.CreditCardMovement{InvoiceID: &invoiceID}
				dbPurchase := FromMovementDomain(purchase)
				db.WithContext(ctx).Create(&dbPurchase)

				payment := fixture.MovementMock(
					fixture.WithMovementUserID("user-test-id"),
					fixture.WithMovementDescription("Pagamento da fatura"),
					fixture.AsMovementExpense(30000),
					fixture.WithMovementType(domain.TypePaymentInvoicePayment),
				)
				payment.ID = &[]uuid.UUID{uuid.New()}[0]
				payment.CreditCardInfo = &domain.CreditCardMovement{InvoiceID: &invoiceID}
				dbPayment := FromMovementDomain(payment)
				db.WithContext(ctx).Create(&dbPayment)

				return repo, []uuid.UUID{invoiceID}
			},
			expectedMovements: 1,
			expectedErr:       nil,
		},
		"should return empty without touching the database when there is no invoice": {
			prepareDB: func() (*MovementRepository, []uuid.UUID) {
				db := setupTestDB()
				_ = db.Callback().Query().Before("gorm:query").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				return NewMovementRepository(db), []uuid.UUID{}
			},
			expectedMovements: 0,
			expectedErr:       nil,
		},
		"should return error when database fails": {
			prepareDB: func() (*MovementRepository, []uuid.UUID) {
				db := setupTestDB()
				_ = db.Callback().Query().Before("gorm:query").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				return NewMovementRepository(db), []uuid.UUID{uuid.New()}
			},
			expectedMovements: 0,
			expectedErr:       fmt.Errorf("error finding movements by invoice ids: %w: %s", ErrDatabaseError, assert.AnError.Error()),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			repo, invoiceIDs := tc.prepareDB()
			ctx := createTestContext()

			results, err := repo.FindByInvoiceIDs(ctx, invoiceIDs)

			assert.Equal(t, tc.expectedErr, err)
			if tc.expectedErr == nil {
				assert.Len(t, results, tc.expectedMovements)

				for _, movement := range results {
					assert.NotEqual(t, domain.TypePaymentInvoicePayment, movement.TypePayment)
					assert.Contains(t, invoiceIDs, *movement.CreditCardInfo.InvoiceID)
					assert.Equal(t, "user-test-id", movement.UserID)
				}
			}
		})
	}
}
