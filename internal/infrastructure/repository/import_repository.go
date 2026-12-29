package repository

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"personal-finance/internal/domain/money"
	"slices"
	"strings"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/plataform/authentication"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	movementInsertBatchSize = 500
	lockNotAvailableCode    = "55P03"
)

var ErrLockNotAvailable = errors.New("lock not available")

type ImportRepository struct{}

func NewImportRepository() *ImportRepository {
	return &ImportRepository{}
}

func (r *ImportRepository) Savepoint(ctx context.Context, tx *gorm.DB, fn func(tx *gorm.DB) error) error {
	return tx.WithContext(ctx).Transaction(fn)
}

func (r *ImportRepository) LockAccount(ctx context.Context, tx *gorm.DB, kind domain.ImportKind, accountID uuid.UUID, wait time.Duration) error {
	key := fmt.Sprintf("import:%s:%s:%s", authentication.UserIDFromContext(ctx), kind, accountID)
	db := unprepared(ctx, tx)

	var previous, applied string
	timeout := fmt.Sprintf("%dms", wait.Milliseconds())
	if err := db.Raw("SELECT current_setting('lock_timeout'), set_config('lock_timeout', ?, true)", timeout).
		Row().Scan(&previous, &applied); err != nil {
		return fmt.Errorf("error setting lock timeout: %w: %w", ErrDatabaseError, err)
	}

	if err := db.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", key).Error; err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == lockNotAvailableCode {
			return fmt.Errorf("error locking import account: %w", ErrLockNotAvailable)
		}
		return fmt.Errorf("error locking import account: %w: %w", ErrDatabaseError, err)
	}

	if err := db.Exec("SELECT set_config('lock_timeout', ?, true)", previous).Error; err != nil {
		return fmt.Errorf("error restoring lock timeout: %w: %w", ErrDatabaseError, err)
	}

	return nil
}

func (r *ImportRepository) FindCreditCard(ctx context.Context, tx *gorm.DB, id uuid.UUID) (domain.CreditCard, error) {
	var dbModel CreditCardDB
	tableName := dbModel.TableName()

	err := BuildBaseQuery(ctx, unprepared(ctx, tx), tableName).First(&dbModel, fmt.Sprintf("%s.id = ?", tableName), id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.CreditCard{}, fmt.Errorf("error finding credit card: %w: %s", ErrCreditCardNotFound, err.Error())
		}
		return domain.CreditCard{}, fmt.Errorf("error finding credit card: %w: %w", ErrDatabaseError, err)
	}

	return dbModel.ToDomain(), nil
}

func (r *ImportRepository) FindWallet(ctx context.Context, tx *gorm.DB, id uuid.UUID) (domain.Wallet, error) {
	return NewWalletRepository(unprepared(ctx, tx)).FindByID(ctx, &id)
}

func (r *ImportRepository) FindExistingHashes(ctx context.Context, tx *gorm.DB, hashes []string) (map[string]bool, error) {
	return NewMovementRepository(unprepared(ctx, tx)).FindExistingHashes(ctx, authentication.UserIDFromContext(ctx), hashes)
}

func (r *ImportRepository) CountMovementsInMonth(ctx context.Context, tx *gorm.DB, year int, month time.Month) (int64, error) {
	return NewMovementRepository(unprepared(ctx, tx)).CountByUserIDAndMonth(ctx, year, month)
}

func (r *ImportRepository) FindInstallments(ctx context.Context, tx *gorm.DB, keys []domain.InstallmentKey, forUpdate bool) (domain.MovementList, error) {
	pairs := make([][]any, len(keys))
	for i, key := range keys {
		pairs[i] = []any{key.GroupID, key.Number}
	}

	query := `SELECT m.*, i.credit_card_id AS invoice_credit_card_id
		FROM movements m LEFT JOIN invoices i ON i.id = m.invoice_id
		WHERE m.user_id = ? AND (m.installment_group_id, m.installment_number) IN ?
		ORDER BY m.id`
	if forUpdate {
		query += " FOR UPDATE OF m"
	}

	var rows []struct {
		MovementDB          `gorm:"embedded"`
		InvoiceCreditCardID *uuid.UUID
	}
	if err := unprepared(ctx, tx).Raw(query, authentication.UserIDFromContext(ctx), pairs).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("error finding installments: %w: %w", ErrDatabaseError, err)
	}

	movements := make(domain.MovementList, len(rows))
	for i, row := range rows {
		movement := row.MovementDB.ToDomain()
		if movement.CreditCardInfo != nil {
			movement.CreditCardInfo.CreditCardID = row.InvoiceCreditCardID
		}
		movements[i] = movement
	}

	return movements, nil
}

func (r *ImportRepository) FindCardInvoices(ctx context.Context, tx *gorm.DB, creditCardID uuid.UUID, from, to time.Time, ids []uuid.UUID) ([]domain.Invoice, error) {
	query := BuildBaseQuery(ctx, unprepared(ctx, tx), "invoices")
	inRange := "invoices.credit_card_id = ? AND invoices.period_end >= ? AND invoices.period_start <= ?"
	if len(ids) > 0 {
		query = query.Where("("+inRange+") OR invoices.id IN ?", creditCardID, from, to, ids)
	} else {
		query = query.Where(inRange, creditCardID, from, to)
	}

	return findInvoices(query)
}

func (r *ImportRepository) LockInvoices(ctx context.Context, tx *gorm.DB, ids []uuid.UUID) ([]domain.Invoice, error) {
	query := BuildBaseQuery(ctx, unprepared(ctx, tx).Clauses(clause.Locking{Strength: "NO KEY UPDATE"}), "invoices").
		Where("invoices.id IN ?", ids)

	return findInvoices(query)
}

func (r *ImportRepository) LockPaymentInvoices(ctx context.Context, tx *gorm.DB, ids []uuid.UUID) ([]domain.Invoice, error) {
	query := BuildBaseQuery(ctx, unprepared(ctx, tx).Clauses(clause.Locking{Strength: "NO KEY UPDATE"}), "invoices").
		Where(`invoices.id IN ? OR EXISTS (SELECT 1 FROM invoices r WHERE r.id IN ? AND r.user_id = invoices.user_id
			AND r.credit_card_id = invoices.credit_card_id
			AND r.due_date + 1 BETWEEN invoices.period_start AND invoices.period_end)`, ids, ids)

	return findInvoices(query)
}

func findInvoices(query *gorm.DB) ([]domain.Invoice, error) {
	var dbInvoices []InvoiceDB
	if err := query.Preload("CreditCard.DefaultWallet").Preload("Wallet").Order("invoices.id").Find(&dbInvoices).Error; err != nil {
		return nil, fmt.Errorf("error finding invoices: %w: %w", ErrDatabaseError, err)
	}

	invoices := make([]domain.Invoice, len(dbInvoices))
	for i, dbInvoice := range dbInvoices {
		invoices[i] = dbInvoice.ToDomain()
	}

	return invoices, nil
}

func (r *ImportRepository) FindOccurrences(ctx context.Context, tx *gorm.DB, keys []domain.OccurrenceKey) (domain.MovementList, error) {
	conditions := make([]string, len(keys))
	args := make([]any, 0, len(keys)*3)
	for i, key := range keys {
		firstDay := time.Date(key.Year, key.Month, 1, 0, 0, 0, 0, time.UTC)
		conditions[i] = "(movements.recurrent_id = ? AND movements.date BETWEEN ? AND ?)"
		args = append(args, key.RecurrentID, firstDay, firstDay.AddDate(0, 1, -1))
	}

	var dbMovements []MovementDB
	err := BuildBaseQuery(ctx, unprepared(ctx, tx).Clauses(clause.Locking{Strength: "UPDATE"}), "movements").
		Where(strings.Join(conditions, " OR "), args...).
		Order("movements.id").
		Find(&dbMovements).Error
	if err != nil {
		return nil, fmt.Errorf("error finding recurrent occurrences: %w: %w", ErrDatabaseError, err)
	}

	movements := make(domain.MovementList, len(dbMovements))
	for i, dbMovement := range dbMovements {
		movements[i] = dbMovement.ToDomain()
	}

	return movements, nil
}

func (r *ImportRepository) LockCreditCards(ctx context.Context, tx *gorm.DB, ids []uuid.UUID) error {
	return lockRows(ctx, tx, "credit_cards", ids)
}

func (r *ImportRepository) LockWallets(ctx context.Context, tx *gorm.DB, ids []uuid.UUID) error {
	return lockRows(ctx, tx, "wallets", ids)
}

func lockRows(ctx context.Context, tx *gorm.DB, table string, ids []uuid.UUID) error {
	query := fmt.Sprintf("SELECT id FROM %s WHERE user_id = ? AND id IN ? ORDER BY id FOR NO KEY UPDATE", table)
	if err := unprepared(ctx, tx).Exec(query, authentication.UserIDFromContext(ctx), ids).Error; err != nil {
		return fmt.Errorf("error locking %s: %w: %w", table, ErrDatabaseError, err)
	}
	return nil
}

func (r *ImportRepository) InsertInvoices(ctx context.Context, tx *gorm.DB, invoices []domain.Invoice) error {
	userID := authentication.UserIDFromContext(ctx)
	now := time.Now()

	rows := make([]InvoiceDB, len(invoices))
	for i, invoice := range invoices {
		invoice.UserID, invoice.DateCreate, invoice.DateUpdate = userID, now, now
		rows[i] = FromInvoiceDomain(invoice)
	}

	if err := unprepared(ctx, tx).Omit(clause.Associations).Create(&rows).Error; err != nil {
		return fmt.Errorf("error creating invoices: %w: %w", ErrDatabaseError, err)
	}

	return nil
}

func (r *ImportRepository) InsertMovements(ctx context.Context, tx *gorm.DB, movements domain.MovementList) error {
	userID := authentication.UserIDFromContext(ctx)

	rows := make([]MovementDB, len(movements))
	for i, movement := range movements {
		now := time.Now()
		movement.UserID, movement.DateCreate, movement.DateUpdate = userID, now, now
		rows[i] = FromMovementDomain(movement)
	}

	err := unprepared(ctx, tx).Session(&gorm.Session{SkipDefaultTransaction: true}).
		Omit(clause.Associations).
		CreateInBatches(&rows, movementInsertBatchSize).Error
	if err != nil {
		return fmt.Errorf("error creating movements: %w: %w", ErrDatabaseError, err)
	}

	return nil
}

func (r *ImportRepository) UpdateMovementAmounts(ctx context.Context, tx *gorm.DB, amounts map[uuid.UUID]money.Cents) error {
	values, args := valuesOf("(?::uuid, ?::bigint)", amounts)
	query := `UPDATE movements SET amount_cents = v.amount, date_update = ?
		FROM (VALUES ` + values + `) AS v(id, amount)
		WHERE movements.id = v.id AND movements.user_id = ?`

	return execMany(ctx, tx, query, len(amounts), ErrMovementNotFound, args)
}

func (r *ImportRepository) AddInvoiceAmounts(ctx context.Context, tx *gorm.DB, deltas map[uuid.UUID]money.Cents) error {
	values, args := valuesOf("(?::uuid, ?::bigint)", deltas)
	query := `UPDATE invoices SET amount_cents = invoices.amount_cents + v.delta, date_update = ?
		FROM (VALUES ` + values + `) AS v(id, delta)
		WHERE invoices.id = v.id AND invoices.user_id = ?`

	return execMany(ctx, tx, query, len(deltas), ErrInvoiceNotFound, args)
}

func (r *ImportRepository) AddWalletBalances(ctx context.Context, tx *gorm.DB, deltas map[uuid.UUID]money.Cents) error {
	values, args := valuesOf("(?::uuid, ?::bigint)", deltas)
	query := `UPDATE wallets SET balance_cents = COALESCE(wallets.balance_cents, 0) + v.delta, date_update = ?
		FROM (VALUES ` + values + `) AS v(id, delta)
		WHERE wallets.id = v.id AND wallets.user_id = ?`

	return execMany(ctx, tx, query, len(deltas), ErrWalletNotFound, args)
}

func (r *ImportRepository) AddCreditLimit(ctx context.Context, tx *gorm.DB, creditCardID uuid.UUID, delta money.Cents) (money.Cents, error) {
	query := "UPDATE credit_cards SET credit_limit_cents = COALESCE(credit_limit_cents, 0) + ?, date_update = ? WHERE id = ? AND user_id = ? RETURNING credit_limit_cents"
	var limit money.Cents
	err := unprepared(ctx, tx).Raw(query, delta, time.Now(), creditCardID, authentication.UserIDFromContext(ctx)).Row().Scan(&limit)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("error updating credit card limit: %w", ErrCreditCardNotFound)
	}
	if err != nil {
		return 0, fmt.Errorf("error updating credit card limit: %w: %w", ErrDatabaseError, err)
	}
	return limit, nil
}

func (r *ImportRepository) UpdateStatementLinks(ctx context.Context, tx *gorm.DB, movements domain.MovementList) error {
	rows := make([]string, len(movements))
	args := []any{time.Now()}
	for i, m := range movements {
		rows[i] = "(?::uuid, ?::text, ?::bigint, ?::date, ?::uuid, ?::text)"
		args = append(args, m.ID, m.Description, m.Amount, m.Date, m.WalletID, m.IdempotencyHash)
	}

	query := `UPDATE movements SET description = v.description, amount_cents = v.amount, date = v.date,
			wallet_id = v.wallet_id, is_paid = true, date_update = ?,
			idempotency_hash = COALESCE(v.hash, movements.idempotency_hash)
		FROM (VALUES ` + strings.Join(rows, ", ") + `) AS v(id, description, amount, date, wallet_id, hash)
		WHERE movements.id = v.id AND movements.user_id = ?`

	return execMany(ctx, tx, query, len(movements), ErrMovementNotFound, args)
}

func valuesOf(row string, values map[uuid.UUID]money.Cents) (string, []any) {
	ids := make([]uuid.UUID, 0, len(values))
	for id := range values {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })

	rows := make([]string, len(ids))
	args := []any{time.Now()}
	for i, id := range ids {
		rows[i] = row
		args = append(args, id, values[id])
	}

	return strings.Join(rows, ", "), args
}

func execMany(ctx context.Context, tx *gorm.DB, query string, expected int, notFound error, args []any) error {
	result := unprepared(ctx, tx).Exec(query, append(args, authentication.UserIDFromContext(ctx))...)
	if result.Error != nil {
		return fmt.Errorf("error updating in batch: %w: %w", ErrDatabaseError, result.Error)
	}
	if result.RowsAffected != int64(expected) {
		return fmt.Errorf("error updating in batch: %w", notFound)
	}
	return nil
}
