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

func setupInvoiceTestDB() *gorm.DB {
	db, _ := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	_ = db.AutoMigrate(&InvoiceDB{}, &CreditCardDB{}, &WalletDB{})

	return db
}

func createInvoiceTestContext() context.Context {
	return context.WithValue(context.Background(), authentication.UserID, "user-test-id")
}

func TestInvoiceRepository_Add(t *testing.T) {
	tests := map[string]struct {
		prepareDB       func() *InvoiceRepository
		input           domain.Invoice
		inputTx         func(repository *InvoiceRepository) *gorm.DB
		expectedErr     error
		expectedInvoice domain.Invoice
	}{
		"should add invoice successfully": {
			prepareDB: func() *InvoiceRepository {
				db := setupInvoiceTestDB()
				return NewInvoiceRepository(db)
			},
			input: fixture.InvoiceMock(),
			inputTx: func(repository *InvoiceRepository) *gorm.DB {
				tx := repository.db.Begin()
				return tx
			},
			expectedInvoice: fixture.InvoiceMock(
				fixture.WithInvoiceUserID("user-test-id"),
			),
			expectedErr: nil,
		},
		"should fail when adding invoice with database error": {
			prepareDB: func() *InvoiceRepository {
				db := setupInvoiceTestDB()
				_ = db.Callback().Create().Before("gorm:create").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				return NewInvoiceRepository(db)
			},
			input: fixture.InvoiceMock(),
			inputTx: func(repository *InvoiceRepository) *gorm.DB {
				tx := repository.db.Begin()
				return tx
			},
			expectedInvoice: domain.Invoice{},
			expectedErr:     fmt.Errorf("error creating invoice: %w: %s", ErrDatabaseError, assert.AnError.Error()),
		},
		"should add invoice with external transaction": {
			prepareDB: func() *InvoiceRepository {
				db := setupInvoiceTestDB()
				return NewInvoiceRepository(db)
			},
			input: fixture.InvoiceMock(
				fixture.WithInvoiceAmount(250000),
			),
			inputTx: func(repository *InvoiceRepository) *gorm.DB {
				return nil
			},
			expectedInvoice: fixture.InvoiceMock(
				fixture.WithInvoiceAmount(250000),
			),
			expectedErr: nil,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			repo := tc.prepareDB()
			tx := tc.inputTx(repo)
			ctx := createInvoiceTestContext()
			defer func() {
				if tx != nil {
					tx.Rollback()
				}
			}()

			result, err := repo.Add(ctx, tx, tc.input)

			assert.Equal(t, tc.expectedErr, err)
			if tc.expectedErr == nil {
				assert.NotNil(t, result.ID)
				assert.NotZero(t, result.DateCreate)
				assert.NotZero(t, result.DateUpdate)
				assert.Equal(t, tc.expectedInvoice.UserID, result.UserID)
				assert.Equal(t, tc.expectedInvoice.Amount, result.Amount)
				assert.Equal(t, tc.expectedInvoice.IsPaid, result.IsPaid)
			}
		})
	}
}

func TestInvoiceRepository_FindByID(t *testing.T) {
	tests := map[string]struct {
		prepareDB       func() (*InvoiceRepository, uuid.UUID)
		expectedErr     error
		expectedInvoice domain.Invoice
	}{
		"should find invoice by id successfully": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)

				invoice := fixture.InvoiceMock()
				dbInvoice := FromInvoiceDomain(invoice)
				_ = db.Create(&dbInvoice)

				return repo, *invoice.ID
			},
			expectedInvoice: fixture.InvoiceMock(),
			expectedErr:     nil,
		},
		"should fail when invoice not found": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)
				return repo, uuid.New()
			},
			expectedInvoice: domain.Invoice{},
			expectedErr:     fmt.Errorf("error finding invoice: %w: %s", ErrInvoiceNotFound, "record not found"),
		},
		"should fail when database query fails": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				_ = db.Callback().Query().Before("gorm:query").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				repo := NewInvoiceRepository(db)
				return repo, uuid.New()
			},
			expectedInvoice: domain.Invoice{},
			expectedErr:     fmt.Errorf("error finding invoice: %w: %s", ErrDatabaseError, assert.AnError.Error()),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			repo, id := tc.prepareDB()
			ctx := createInvoiceTestContext()

			result, err := repo.FindByID(ctx, id)

			assert.Equal(t, tc.expectedErr, err)
			if tc.expectedErr == nil {
				assert.Equal(t, tc.expectedInvoice.Amount, result.Amount)
				assert.Equal(t, tc.expectedInvoice.IsPaid, result.IsPaid)
				assert.Equal(t, tc.expectedInvoice.PeriodStart, result.PeriodStart)
				assert.Equal(t, tc.expectedInvoice.PeriodEnd, result.PeriodEnd)
			}
		})
	}
}

func TestInvoiceRepository_FindOpenByMonth(t *testing.T) {
	tests := map[string]struct {
		prepareDB        func() *InvoiceRepository
		date             time.Time
		expectedInvoices int
		expectedErr      error
	}{
		"should find open invoices by month successfully": {
			prepareDB: func() *InvoiceRepository {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)

				paidInvoice := fixture.InvoiceMock(
					fixture.WithInvoiceDueDate(time.Date(2023, 10, 15, 0, 0, 0, 0, time.UTC)),
					fixture.WithInvoiceIsPaid(true),
				)
				dbPaidInvoice := FromInvoiceDomain(paidInvoice)
				_ = db.Create(&dbPaidInvoice)

				invoice1 := fixture.InvoiceMock(
					fixture.WithInvoiceDueDate(time.Date(2023, 10, 15, 0, 0, 0, 0, time.UTC)),
					fixture.WithInvoiceIsPaid(false),
				)
				invoice1.ID = &[]uuid.UUID{uuid.New()}[0]
				dbInvoice1 := FromInvoiceDomain(invoice1)
				_ = db.Create(&dbInvoice1)

				invoice2 := fixture.InvoiceMock(
					fixture.WithInvoiceDueDate(time.Date(2023, 10, 25, 0, 0, 0, 0, time.UTC)),
					fixture.WithInvoiceIsPaid(false),
				)
				invoice2.ID = &[]uuid.UUID{uuid.New()}[0]
				dbInvoice2 := FromInvoiceDomain(invoice2)
				_ = db.Create(&dbInvoice2)

				return repo
			},
			date:             time.Date(2023, 10, 15, 0, 0, 0, 0, time.UTC),
			expectedInvoices: 2,
			expectedErr:      nil,
		},
		"should return empty list when no open invoices found": {
			prepareDB: func() *InvoiceRepository {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)

				paidInvoice := fixture.InvoiceMock(
					fixture.WithInvoiceDueDate(time.Date(2023, 12, 15, 0, 0, 0, 0, time.UTC)),
					fixture.WithInvoiceIsPaid(true),
				)
				dbPaidInvoice := FromInvoiceDomain(paidInvoice)
				_ = db.Create(&dbPaidInvoice)

				return repo
			},
			date:             time.Date(2023, 12, 15, 0, 0, 0, 0, time.UTC),
			expectedInvoices: 0,
			expectedErr:      nil,
		},
		"should return empty list when no invoices found in month": {
			prepareDB: func() *InvoiceRepository {
				db := setupInvoiceTestDB()
				return NewInvoiceRepository(db)
			},
			date:             time.Date(2023, 12, 15, 0, 0, 0, 0, time.UTC),
			expectedInvoices: 0,
			expectedErr:      nil,
		},
		"should fail when database query fails": {
			prepareDB: func() *InvoiceRepository {
				db := setupInvoiceTestDB()
				_ = db.Callback().Query().Before("gorm:query").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				return NewInvoiceRepository(db)
			},
			date:             time.Date(2023, 10, 15, 0, 0, 0, 0, time.UTC),
			expectedInvoices: 0,
			expectedErr:      fmt.Errorf("error finding invoices by month: %w: %s", ErrDatabaseError, assert.AnError.Error()),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			repo := tc.prepareDB()
			ctx := createInvoiceTestContext()

			results, err := repo.FindOpenByMonth(ctx, tc.date)

			assert.Equal(t, tc.expectedErr, err)
			if tc.expectedErr == nil {
				assert.Len(t, results, tc.expectedInvoices)
				for _, invoice := range results {
					assert.False(t, invoice.IsPaid, "Invoice should be unpaid (is_paid = false)")
				}
			}
		})
	}
}

func TestInvoiceRepository_FindByMonth(t *testing.T) {
	tests := map[string]struct {
		prepareDB        func() *InvoiceRepository
		date             time.Time
		expectedInvoices int
		expectedErr      error
	}{
		"should find all invoices by month successfully": {
			prepareDB: func() *InvoiceRepository {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)

				paidInvoice := fixture.InvoiceMock(
					fixture.WithInvoiceDueDate(time.Date(2023, 10, 15, 0, 0, 0, 0, time.UTC)),
					fixture.WithInvoiceIsPaid(true),
				)
				dbPaidInvoice := FromInvoiceDomain(paidInvoice)
				_ = db.Create(&dbPaidInvoice)

				unpaidInvoice := fixture.InvoiceMock(
					fixture.WithInvoiceDueDate(time.Date(2023, 10, 20, 0, 0, 0, 0, time.UTC)),
					fixture.WithInvoiceIsPaid(false),
				)
				unpaidInvoice.ID = &[]uuid.UUID{uuid.New()}[0]
				dbUnpaidInvoice := FromInvoiceDomain(unpaidInvoice)
				_ = db.Create(&dbUnpaidInvoice)

				otherMonthInvoice := fixture.InvoiceMock(
					fixture.WithInvoiceDueDate(time.Date(2023, 11, 15, 0, 0, 0, 0, time.UTC)),
					fixture.WithInvoiceIsPaid(false),
				)
				otherMonthInvoice.ID = &[]uuid.UUID{uuid.New()}[0]
				dbOtherMonthInvoice := FromInvoiceDomain(otherMonthInvoice)
				_ = db.Create(&dbOtherMonthInvoice)

				return repo
			},
			date:             time.Date(2023, 10, 15, 0, 0, 0, 0, time.UTC),
			expectedInvoices: 2,
			expectedErr:      nil,
		},
		"should find only paid invoices when all are paid": {
			prepareDB: func() *InvoiceRepository {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)

				paidInvoice1 := fixture.InvoiceMock(
					fixture.WithInvoiceDueDate(time.Date(2023, 10, 15, 0, 0, 0, 0, time.UTC)),
					fixture.WithInvoiceIsPaid(true),
				)
				dbPaidInvoice1 := FromInvoiceDomain(paidInvoice1)
				_ = db.Create(&dbPaidInvoice1)

				paidInvoice2 := fixture.InvoiceMock(
					fixture.WithInvoiceDueDate(time.Date(2023, 10, 20, 0, 0, 0, 0, time.UTC)),
					fixture.WithInvoiceIsPaid(true),
				)
				paidInvoice2.ID = &[]uuid.UUID{uuid.New()}[0]
				dbPaidInvoice2 := FromInvoiceDomain(paidInvoice2)
				_ = db.Create(&dbPaidInvoice2)

				return repo
			},
			date:             time.Date(2023, 10, 15, 0, 0, 0, 0, time.UTC),
			expectedInvoices: 2,
			expectedErr:      nil,
		},
		"should find only unpaid invoices when all are unpaid": {
			prepareDB: func() *InvoiceRepository {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)

				unpaidInvoice1 := fixture.InvoiceMock(
					fixture.WithInvoiceDueDate(time.Date(2023, 10, 15, 0, 0, 0, 0, time.UTC)),
					fixture.WithInvoiceIsPaid(false),
				)
				dbUnpaidInvoice1 := FromInvoiceDomain(unpaidInvoice1)
				_ = db.Create(&dbUnpaidInvoice1)

				unpaidInvoice2 := fixture.InvoiceMock(
					fixture.WithInvoiceDueDate(time.Date(2023, 10, 20, 0, 0, 0, 0, time.UTC)),
					fixture.WithInvoiceIsPaid(false),
				)
				unpaidInvoice2.ID = &[]uuid.UUID{uuid.New()}[0]
				dbUnpaidInvoice2 := FromInvoiceDomain(unpaidInvoice2)
				_ = db.Create(&dbUnpaidInvoice2)

				return repo
			},
			date:             time.Date(2023, 10, 15, 0, 0, 0, 0, time.UTC),
			expectedInvoices: 2,
			expectedErr:      nil,
		},
		"should return empty list when no invoices found in month": {
			prepareDB: func() *InvoiceRepository {
				db := setupInvoiceTestDB()
				return NewInvoiceRepository(db)
			},
			date:             time.Date(2023, 12, 15, 0, 0, 0, 0, time.UTC),
			expectedInvoices: 0,
			expectedErr:      nil,
		},
		"should fail when database query fails": {
			prepareDB: func() *InvoiceRepository {
				db := setupInvoiceTestDB()
				_ = db.Callback().Query().Before("gorm:query").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				return NewInvoiceRepository(db)
			},
			date:             time.Date(2023, 10, 15, 0, 0, 0, 0, time.UTC),
			expectedInvoices: 0,
			expectedErr:      fmt.Errorf("error finding invoices by month: %w: %s", ErrDatabaseError, assert.AnError.Error()),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			repo := tc.prepareDB()
			ctx := createInvoiceTestContext()

			results, err := repo.FindByMonth(ctx, tc.date)

			assert.Equal(t, tc.expectedErr, err)
			if tc.expectedErr == nil {
				assert.Len(t, results, tc.expectedInvoices)
				for _, invoice := range results {
					invoiceMonth := invoice.DueDate.Month()
					invoiceYear := invoice.DueDate.Year()
					expectedMonth := tc.date.Month()
					expectedYear := tc.date.Year()
					assert.Equal(t, expectedMonth, invoiceMonth, "Invoice should be from the expected month")
					assert.Equal(t, expectedYear, invoiceYear, "Invoice should be from the expected year")
				}
			}
		})
	}
}

func TestInvoiceRepository_FindByMonthAndCreditCard(t *testing.T) {
	invoiceNovemberID := uuid.New()
	invoiceDecemberID := uuid.New()
	creditCardID1 := uuid.New()

	tests := map[string]struct {
		prepareDB     func() (*InvoiceRepository, uuid.UUID)
		date          time.Time
		expectInvoice domain.Invoice
		expectedErr   error
	}{
		"should find invoice by month and credit card successfully": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)

				invoiceNovember := fixture.InvoiceMock(
					fixture.WithID(invoiceNovemberID),
					fixture.WithInvoiceCreditCardID(creditCardID1),
					fixture.WithInvoicePeriod(
						time.Date(2023, 10, 1, 0, 0, 0, 0, time.UTC),
						time.Date(2023, 10, 31, 0, 0, 0, 0, time.UTC),
					),
					fixture.WithInvoiceDueDate(time.Date(2023, 11, 3, 0, 0, 0, 0, time.UTC)),
				)

				dbInvoiceNovember := FromInvoiceDomain(invoiceNovember)
				_ = db.Create(&dbInvoiceNovember)

				invoiceDecember := fixture.InvoiceMock(
					fixture.WithID(invoiceDecemberID),
					fixture.WithInvoiceCreditCardID(creditCardID1),
					fixture.WithInvoicePeriod(
						time.Date(2023, 11, 1, 0, 0, 0, 0, time.UTC),
						time.Date(2023, 11, 31, 0, 0, 0, 0, time.UTC),
					),
					fixture.WithInvoiceDueDate(time.Date(2023, 12, 3, 0, 0, 0, 0, time.UTC)),
				)

				dbInvoiceDecember := FromInvoiceDomain(invoiceDecember)
				_ = db.Create(&dbInvoiceDecember)

				return repo, creditCardID1
			},
			date: time.Date(2023, 10, 15, 0, 0, 0, 0, time.UTC),
			expectInvoice: fixture.InvoiceMock(
				fixture.WithID(invoiceNovemberID),
				fixture.WithInvoiceCreditCardID(creditCardID1),
				fixture.WithInvoicePeriod(
					time.Date(2023, 10, 1, 0, 0, 0, 0, time.UTC),
					time.Date(2023, 10, 31, 0, 0, 0, 0, time.UTC),
				),
				fixture.WithInvoiceDueDate(time.Date(2023, 11, 3, 0, 0, 0, 0, time.UTC)),
			),
			expectedErr: nil,
		},
		"should find closing middle of month invoice by month and credit card successfully": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)

				invoiceNovember := fixture.InvoiceMock(
					fixture.WithID(invoiceNovemberID),
					fixture.WithInvoiceCreditCardID(creditCardID1),
					fixture.WithInvoicePeriod(
						time.Date(2023, 10, 15, 0, 0, 0, 0, time.UTC),
						time.Date(2023, 11, 14, 0, 0, 0, 0, time.UTC),
					),
					fixture.WithInvoiceDueDate(time.Date(2023, 11, 18, 0, 0, 0, 0, time.UTC)),
				)

				dbInvoiceNovember := FromInvoiceDomain(invoiceNovember)
				_ = db.Create(&dbInvoiceNovember)

				invoiceDecember := fixture.InvoiceMock(
					fixture.WithID(invoiceDecemberID),
					fixture.WithInvoiceCreditCardID(creditCardID1),
					fixture.WithInvoicePeriod(
						time.Date(2023, 11, 15, 0, 0, 0, 0, time.UTC),
						time.Date(2023, 12, 14, 0, 0, 0, 0, time.UTC),
					),
					fixture.WithInvoiceDueDate(time.Date(2023, 12, 18, 0, 0, 0, 0, time.UTC)),
				)

				dbInvoiceDecember := FromInvoiceDomain(invoiceDecember)
				_ = db.Create(&dbInvoiceDecember)

				return repo, creditCardID1
			},
			date: time.Date(2023, 11, 15, 0, 0, 0, 0, time.UTC),
			expectInvoice: fixture.InvoiceMock(
				fixture.WithID(invoiceDecemberID),
				fixture.WithInvoiceCreditCardID(creditCardID1),
				fixture.WithInvoicePeriod(
					time.Date(2023, 11, 15, 0, 0, 0, 0, time.UTC),
					time.Date(2023, 12, 14, 0, 0, 0, 0, time.UTC),
				),
				fixture.WithInvoiceDueDate(time.Date(2023, 12, 18, 0, 0, 0, 0, time.UTC)),
			),
			expectedErr: nil,
		},
		"should fail when no invoice found": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)
				return repo, uuid.New()
			},
			date:          time.Date(2023, 10, 15, 0, 0, 0, 0, time.UTC),
			expectInvoice: domain.Invoice{},
			expectedErr:   fmt.Errorf("error finding invoices by month and credit card: %w: %s", ErrInvoiceNotFound, "record not found"),
		},
		"should fail when database query fails": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				_ = db.Callback().Query().Before("gorm:query").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				repo := NewInvoiceRepository(db)
				return repo, uuid.New()
			},
			date:          time.Date(2023, 10, 15, 0, 0, 0, 0, time.UTC),
			expectInvoice: domain.Invoice{},
			expectedErr:   fmt.Errorf("error finding invoices by month and credit card: %w: %s", ErrDatabaseError, assert.AnError.Error()),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			repo, creditCardID := tc.prepareDB()
			ctx := createInvoiceTestContext()

			result, err := repo.FindByMonthAndCreditCard(ctx, tc.date, creditCardID)

			assert.Equal(t, tc.expectedErr, err)
			assert.Equal(t, tc.expectInvoice, result)
		})
	}
}

func TestInvoiceRepository_AddAmount(t *testing.T) {
	tests := map[string]struct {
		prepareDB       func() (*InvoiceRepository, uuid.UUID)
		delta           money.Cents
		expectedErr     error
		expectedInvoice domain.Invoice
	}{
		"should update amount successfully": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)

				invoice := fixture.InvoiceMock()
				dbInvoice := FromInvoiceDomain(invoice)
				_ = db.Create(&dbInvoice)

				return repo, *invoice.ID
			},
			delta: 200000,
			expectedInvoice: fixture.InvoiceMock(
				fixture.WithInvoiceAmount(50000),
			),
			expectedErr: nil,
		},
		"should fail when invoice not found": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)
				return repo, uuid.New()
			},
			delta:           200000,
			expectedInvoice: domain.Invoice{},
			expectedErr:     fmt.Errorf("error finding invoice: %w: %s", ErrInvoiceNotFound, "record not found"),
		},
		"should fail when database query fails": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				invoice := fixture.InvoiceMock()
				dbInvoice := FromInvoiceDomain(invoice)
				_ = db.Create(&dbInvoice)
				_ = db.Callback().Query().Before("gorm:query").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				repo := NewInvoiceRepository(db)
				return repo, *invoice.ID
			},
			delta:           200000,
			expectedInvoice: domain.Invoice{},
			expectedErr:     fmt.Errorf("error finding invoice: %w: %s", ErrDatabaseError, assert.AnError.Error()),
		},
		"should fail when database update fails": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)

				invoice := fixture.InvoiceMock()
				dbInvoice := FromInvoiceDomain(invoice)
				_ = db.Create(&dbInvoice)

				_ = db.Callback().Update().Before("gorm:update").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})

				return repo, *invoice.ID
			},
			delta:           200000,
			expectedInvoice: domain.Invoice{},
			expectedErr:     fmt.Errorf("error updating invoice amount: %w: %s", ErrDatabaseError, assert.AnError.Error()),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			repo, id := tc.prepareDB()
			ctx := createInvoiceTestContext()

			result, err := repo.AddAmount(ctx, nil, id, tc.delta)

			assert.Equal(t, tc.expectedErr, err)
			if tc.expectedErr == nil {
				assert.Equal(t, tc.expectedInvoice.Amount, result.Amount)
			}
		})
	}
}

func TestInvoiceRepository_UpdateStatus(t *testing.T) {
	tests := map[string]struct {
		prepareDB       func() (*InvoiceRepository, uuid.UUID)
		isPaid          bool
		paymentDate     *time.Time
		walletID        *uuid.UUID
		expectedErr     error
		expectedInvoice domain.Invoice
	}{
		"should update status to paid successfully": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)

				invoice := fixture.InvoiceMock()
				dbInvoice := FromInvoiceDomain(invoice)
				_ = db.Create(&dbInvoice)

				return repo, *invoice.ID
			},
			isPaid:      true,
			paymentDate: &[]time.Time{time.Now()}[0],
			walletID:    &fixture.WalletID,
			expectedInvoice: fixture.InvoiceMock(
				fixture.WithInvoiceIsPaid(true),
			),
			expectedErr: nil,
		},
		"should update status to unpaid successfully": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)

				invoice := fixture.InvoiceMock(
					fixture.WithInvoiceIsPaid(true),
				)
				dbInvoice := FromInvoiceDomain(invoice)
				_ = db.Create(&dbInvoice)

				return repo, *invoice.ID
			},
			isPaid:      false,
			paymentDate: nil,
			walletID:    nil,
			expectedInvoice: fixture.InvoiceMock(
				fixture.WithInvoiceIsPaid(false),
			),
			expectedErr: nil,
		},
		"should fail when invoice not found": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)
				return repo, uuid.New()
			},
			isPaid:          true,
			paymentDate:     &[]time.Time{time.Now()}[0],
			walletID:        &fixture.WalletID,
			expectedInvoice: domain.Invoice{},
			expectedErr:     fmt.Errorf("error finding invoice: %w: %s", ErrInvoiceNotFound, "record not found"),
		},
		"should fail when database query fails": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				invoice := fixture.InvoiceMock()
				dbInvoice := FromInvoiceDomain(invoice)
				_ = db.Create(&dbInvoice)
				_ = db.Callback().Query().Before("gorm:query").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				repo := NewInvoiceRepository(db)
				return repo, *invoice.ID
			},
			isPaid:          true,
			paymentDate:     &[]time.Time{time.Now()}[0],
			walletID:        &fixture.WalletID,
			expectedInvoice: domain.Invoice{},
			expectedErr:     fmt.Errorf("error finding invoice: %w: %s", ErrDatabaseError, assert.AnError.Error()),
		},
		"should fail when database update fails": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)

				invoice := fixture.InvoiceMock()
				dbInvoice := FromInvoiceDomain(invoice)
				_ = db.Create(&dbInvoice)

				_ = db.Callback().Update().Before("gorm:update").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})

				return repo, *invoice.ID
			},
			isPaid:          true,
			paymentDate:     &[]time.Time{time.Now()}[0],
			walletID:        &fixture.WalletID,
			expectedInvoice: domain.Invoice{},
			expectedErr:     fmt.Errorf("error updating invoice status: %w: %s", ErrDatabaseError, assert.AnError.Error()),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			repo, id := tc.prepareDB()
			ctx := createInvoiceTestContext()

			result, err := repo.UpdateStatus(ctx, nil, id, tc.isPaid, tc.paymentDate, tc.walletID)

			assert.Equal(t, tc.expectedErr, err)
			if tc.expectedErr == nil {
				assert.Equal(t, tc.isPaid, result.IsPaid)
				if tc.paymentDate != nil {
					assert.NotNil(t, result.PaymentDate)
				}
				if tc.walletID != nil {
					assert.Equal(t, *tc.walletID, *result.WalletID)
				}
			}
		})
	}
}

func TestInvoiceRepository_FindOpenByCreditCard(t *testing.T) {
	tests := map[string]struct {
		prepareDB        func() (*InvoiceRepository, uuid.UUID)
		expectedInvoices int
		expectedErr      error
	}{
		"should find open invoices by credit card successfully": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)

				creditCardID := uuid.New()

				paidInvoice := fixture.InvoiceMock(
					fixture.WithInvoiceCreditCardID(creditCardID),
					fixture.WithInvoiceIsPaid(true),
				)
				dbPaidInvoice := FromInvoiceDomain(paidInvoice)
				_ = db.Create(&dbPaidInvoice)

				openInvoice1 := fixture.InvoiceMock(
					fixture.WithInvoiceCreditCardID(creditCardID),
					fixture.WithInvoiceIsPaid(false),
					fixture.WithInvoiceAmount(150000),
				)
				openInvoice1.ID = &[]uuid.UUID{uuid.New()}[0]
				dbOpenInvoice1 := FromInvoiceDomain(openInvoice1)
				_ = db.Create(&dbOpenInvoice1)

				openInvoice2 := fixture.InvoiceMock(
					fixture.WithInvoiceCreditCardID(creditCardID),
					fixture.WithInvoiceIsPaid(false),
					fixture.WithInvoiceAmount(80000),
				)
				openInvoice2.ID = &[]uuid.UUID{uuid.New()}[0]
				dbOpenInvoice2 := FromInvoiceDomain(openInvoice2)
				_ = db.Create(&dbOpenInvoice2)

				otherCreditCardID := uuid.New()
				otherCardInvoice := fixture.InvoiceMock(
					fixture.WithInvoiceCreditCardID(otherCreditCardID),
					fixture.WithInvoiceIsPaid(false),
				)
				otherCardInvoice.ID = &[]uuid.UUID{uuid.New()}[0]
				dbOtherCardInvoice := FromInvoiceDomain(otherCardInvoice)
				_ = db.Create(&dbOtherCardInvoice)

				return repo, creditCardID
			},
			expectedInvoices: 2,
			expectedErr:      nil,
		},
		"should return empty list when no open invoices found": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)

				creditCardID := uuid.New()

				paidInvoice := fixture.InvoiceMock(
					fixture.WithInvoiceCreditCardID(creditCardID),
					fixture.WithInvoiceIsPaid(true),
				)
				dbPaidInvoice := FromInvoiceDomain(paidInvoice)
				_ = db.Create(&dbPaidInvoice)

				return repo, creditCardID
			},
			expectedInvoices: 0,
			expectedErr:      nil,
		},
		"should return empty list when credit card has no invoices": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				repo := NewInvoiceRepository(db)
				return repo, uuid.New()
			},
			expectedInvoices: 0,
			expectedErr:      nil,
		},
		"should fail when database query fails": {
			prepareDB: func() (*InvoiceRepository, uuid.UUID) {
				db := setupInvoiceTestDB()
				_ = db.Callback().Query().Before("gorm:query").Register("force_error", func(db *gorm.DB) {
					_ = db.AddError(assert.AnError)
				})
				repo := NewInvoiceRepository(db)
				return repo, uuid.New()
			},
			expectedInvoices: 0,
			expectedErr:      fmt.Errorf("error finding open invoices by credit card: %w: %s", ErrDatabaseError, assert.AnError.Error()),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			repo, creditCardID := tc.prepareDB()
			ctx := createInvoiceTestContext()

			results, err := repo.FindOpenByCreditCard(ctx, creditCardID)

			assert.Equal(t, tc.expectedErr, err)
			if tc.expectedErr == nil {
				assert.Len(t, results, tc.expectedInvoices)
				for _, invoice := range results {
					assert.Equal(t, creditCardID, *invoice.CreditCardID)
					assert.False(t, invoice.IsPaid)
				}
			}
		})
	}
}
