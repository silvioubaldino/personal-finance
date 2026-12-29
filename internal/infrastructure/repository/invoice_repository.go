package repository

import (
	"context"
	"errors"
	"fmt"
	"personal-finance/internal/domain/money"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/plataform/authentication"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrInvoiceNotFound = errors.New("invoice not found")

type InvoiceRepository struct {
	db *gorm.DB
}

func NewInvoiceRepository(db *gorm.DB) *InvoiceRepository {
	return &InvoiceRepository{
		db: db,
	}
}

func (r *InvoiceRepository) Add(ctx context.Context, tx *gorm.DB, invoice domain.Invoice) (domain.Invoice, error) {
	var isLocalTx bool
	if tx == nil {
		isLocalTx = true
		tx = r.db.WithContext(ctx).Begin()
		defer tx.Rollback()
	}

	userID := ctx.Value(authentication.UserID).(string)
	now := time.Now()
	id := uuid.New()

	invoice.ID = &id
	invoice.DateCreate = now
	invoice.DateUpdate = now
	invoice.UserID = userID

	dbInvoice := FromInvoiceDomain(invoice)

	if err := tx.WithContext(ctx).Create(&dbInvoice).Error; err != nil {
		return domain.Invoice{}, fmt.Errorf("error creating invoice: %w: %s", ErrDatabaseError, err.Error())
	}

	if isLocalTx {
		if err := tx.Commit().Error; err != nil {
			return domain.Invoice{}, fmt.Errorf("error committing transaction: %w: %s", ErrDatabaseError, err.Error())
		}
	}

	return dbInvoice.ToDomain(), nil
}

func (r *InvoiceRepository) FindByID(ctx context.Context, id uuid.UUID) (domain.Invoice, error) {
	var dbModel InvoiceDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	if err := query.First(&dbModel, fmt.Sprintf("%s.id = ?", tableName), id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.Invoice{}, fmt.Errorf("error finding invoice: %w: %s", ErrInvoiceNotFound, err.Error())
		}
		return domain.Invoice{}, fmt.Errorf("error finding invoice: %w: %s", ErrDatabaseError, err.Error())
	}

	return dbModel.ToDomain(), nil
}

func (r *InvoiceRepository) FindOpenByMonth(ctx context.Context, date time.Time) ([]domain.Invoice, error) {
	var dbModel InvoiceDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	firstDay := time.Date(date.Year(), date.Month(), 1, 0, 0, 0, 0, date.Location())
	lastDay := firstDay.AddDate(0, 1, -1).Add(23*time.Hour + 59*time.Minute + 59*time.Second)

	var dbInvoices []InvoiceDB
	err := query.Where(
		fmt.Sprintf("%s.due_date >= ? AND %s.due_date <= ? AND %s.is_paid = false", tableName, tableName, tableName),
		firstDay, lastDay,
	).Find(&dbInvoices).Error
	if err != nil {
		return nil, fmt.Errorf("error finding invoices by month: %w: %s", ErrDatabaseError, err.Error())
	}

	invoices := make([]domain.Invoice, len(dbInvoices))
	for i, dbInvoice := range dbInvoices {
		invoices[i] = dbInvoice.ToDomain()
	}

	return invoices, nil
}

func (r *InvoiceRepository) FindByPeriod(ctx context.Context, period domain.Period) ([]domain.Invoice, error) {
	var dbModel InvoiceDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	var dbInvoices []InvoiceDB
	err := query.Where(
		fmt.Sprintf("%s.due_date >= ? AND %s.due_date <= ?", tableName, tableName),
		period.From, period.To,
	).Order(fmt.Sprintf("%s.due_date ASC", tableName)).Find(&dbInvoices).Error
	if err != nil {
		return nil, fmt.Errorf("error finding invoices by period: %w: %s", ErrDatabaseError, err.Error())
	}

	invoices := make([]domain.Invoice, len(dbInvoices))
	for i, dbInvoice := range dbInvoices {
		invoices[i] = dbInvoice.ToDomain()
	}

	return invoices, nil
}

func (r *InvoiceRepository) FindByMonth(ctx context.Context, date time.Time) ([]domain.Invoice, error) {
	var dbModel InvoiceDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	firstDay := time.Date(date.Year(), date.Month(), 1, 0, 0, 0, 0, date.Location())
	lastDay := firstDay.AddDate(0, 1, -1).Add(23*time.Hour + 59*time.Minute + 59*time.Second)

	var dbInvoices []InvoiceDB
	err := query.Where(
		fmt.Sprintf("%s.due_date >= ? AND %s.due_date <= ?", tableName, tableName),
		firstDay, lastDay,
	).Find(&dbInvoices).Error
	if err != nil {
		return nil, fmt.Errorf("error finding invoices by month: %w: %s", ErrDatabaseError, err.Error())
	}

	invoices := make([]domain.Invoice, len(dbInvoices))
	for i, dbInvoice := range dbInvoices {
		invoices[i] = dbInvoice.ToDomain()
	}

	return invoices, nil
}

func (r *InvoiceRepository) FindByMonthAndCreditCard(ctx context.Context, date time.Time, creditCardID uuid.UUID) (domain.Invoice, error) {
	var dbModel InvoiceDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	var dbInvoices InvoiceDB
	err := query.Where(
		fmt.Sprintf("%s.credit_card_id = ? AND ? BETWEEN %s.period_start AND %s.period_end",
			tableName, tableName, tableName),
		creditCardID, date,
	).First(&dbInvoices).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.Invoice{}, fmt.Errorf("error finding invoices by month and credit card: %w: %s", ErrInvoiceNotFound, err.Error())
		}
		return domain.Invoice{}, fmt.Errorf("error finding invoices by month and credit card: %w: %s", ErrDatabaseError, err.Error())
	}

	return dbInvoices.ToDomain(), nil
}

func (r *InvoiceRepository) FindOpenByCreditCard(ctx context.Context, creditCardID uuid.UUID) ([]domain.Invoice, error) {
	var dbModel InvoiceDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	query.Where(
		fmt.Sprintf("%s.credit_card_id = ? AND %s.is_paid = false", tableName, tableName),
		creditCardID,
	)

	var dbInvoices []InvoiceDB
	err := query.Find(&dbInvoices).Error
	if err != nil {
		return nil, fmt.Errorf("error finding open invoices by credit card: %w: %s", ErrDatabaseError, err.Error())
	}

	invoices := make([]domain.Invoice, len(dbInvoices))
	for i, dbInvoice := range dbInvoices {
		invoices[i] = dbInvoice.ToDomain()
	}

	return invoices, nil
}

func (r *InvoiceRepository) FindUnpaid(ctx context.Context) ([]domain.Invoice, error) {
	var dbModel InvoiceDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	var dbInvoices []InvoiceDB
	err := query.
		Where(fmt.Sprintf("%s.is_paid = false", tableName)).
		Order(fmt.Sprintf("%s.due_date ASC", tableName)).
		Find(&dbInvoices).Error
	if err != nil {
		return nil, fmt.Errorf("error finding unpaid invoices: %w: %s", ErrDatabaseError, err.Error())
	}

	invoices := make([]domain.Invoice, len(dbInvoices))
	for i, dbInvoice := range dbInvoices {
		invoices[i] = dbInvoice.ToDomain()
	}

	return invoices, nil
}

func (r *InvoiceRepository) FindByIDForUpdate(ctx context.Context, tx *gorm.DB, id uuid.UUID) (domain.Invoice, error) {
	return r.findInTx(ctx, tx.Clauses(clause.Locking{Strength: "NO KEY UPDATE"}), id)
}

func (r *InvoiceRepository) findInTx(ctx context.Context, tx *gorm.DB, id uuid.UUID) (domain.Invoice, error) {
	var dbModel InvoiceDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, tx, tableName)
	query = r.appendPreloads(query)
	if err := query.First(&dbModel, fmt.Sprintf("%s.id = ?", tableName), id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.Invoice{}, fmt.Errorf("error finding invoice: %w: %s", ErrInvoiceNotFound, err.Error())
		}
		return domain.Invoice{}, fmt.Errorf("error finding invoice: %w: %s", ErrDatabaseError, err.Error())
	}

	return dbModel.ToDomain(), nil
}

func (r *InvoiceRepository) AddAmount(ctx context.Context, tx *gorm.DB, id uuid.UUID, delta money.Cents) (domain.Invoice, error) {
	return r.updateColumns(ctx, tx, id, "error updating invoice amount", map[string]interface{}{
		"amount_cents": gorm.Expr("amount_cents + ?", delta),
	})
}

func (r *InvoiceRepository) UpdateStatus(
	ctx context.Context,
	tx *gorm.DB,
	id uuid.UUID,
	isPaid bool,
	paymentDate *time.Time,
	walletID *uuid.UUID,
) (domain.Invoice, error) {
	return r.updateColumns(ctx, tx, id, "error updating invoice status", map[string]interface{}{
		"is_paid":      isPaid,
		"payment_date": paymentDate,
		"wallet_id":    walletID,
	})
}

func (r *InvoiceRepository) updateColumns(
	ctx context.Context,
	tx *gorm.DB,
	id uuid.UUID,
	failure string,
	columns map[string]interface{},
) (domain.Invoice, error) {
	var isLocalTx bool
	if tx == nil {
		isLocalTx = true
		tx = r.db.WithContext(ctx).Begin()
		defer tx.Rollback()
	}

	userID := ctx.Value(authentication.UserID).(string)
	columns["date_update"] = time.Now()

	result := tx.WithContext(ctx).Model(&InvoiceDB{}).
		Where("id = ? AND user_id = ?", id, userID).
		Updates(columns)
	if err := result.Error; err != nil {
		return domain.Invoice{}, fmt.Errorf("%s: %w: %s", failure, ErrDatabaseError, err.Error())
	}
	if result.RowsAffected == 0 {
		return domain.Invoice{}, fmt.Errorf("error finding invoice: %w: %s", ErrInvoiceNotFound, gorm.ErrRecordNotFound.Error())
	}

	invoice, err := r.findInTx(ctx, tx, id)
	if err != nil {
		return domain.Invoice{}, err
	}

	if isLocalTx {
		if err := tx.Commit().Error; err != nil {
			return domain.Invoice{}, fmt.Errorf("error committing transaction: %w: %s", ErrDatabaseError, err.Error())
		}
	}

	return invoice, nil
}

func (r *InvoiceRepository) appendPreloads(query *gorm.DB) *gorm.DB {
	return query.Preload("CreditCard.DefaultWallet").Preload("Wallet")
}

func (r *InvoiceRepository) FindAllByUserID(ctx context.Context) ([]domain.Invoice, error) {
	var dbModels []InvoiceDB
	var dbModel InvoiceDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	if err := query.Order(fmt.Sprintf("%s.due_date DESC", tableName)).Find(&dbModels).Error; err != nil {
		return nil, fmt.Errorf("error finding all invoices: %w: %s", ErrDatabaseError, err.Error())
	}

	invoices := make([]domain.Invoice, len(dbModels))
	for i, m := range dbModels {
		invoices[i] = m.ToDomain()
	}

	return invoices, nil
}

func (r *InvoiceRepository) DeleteAllByUserID(ctx context.Context, tx *gorm.DB, userID string) error {
	db := r.db
	if tx != nil {
		db = tx
	}

	err := db.WithContext(ctx).
		Where("user_id = ?", userID).
		Delete(&InvoiceDB{}).Error
	if err != nil {
		return fmt.Errorf("error deleting invoices: %w: %s", ErrDatabaseError, err.Error())
	}

	return nil
}
