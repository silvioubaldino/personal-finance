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

type MovementRepository struct {
	db *gorm.DB
}

func NewMovementRepository(db *gorm.DB) *MovementRepository {
	return &MovementRepository{
		db: db,
	}
}

func (r *MovementRepository) Add(ctx context.Context, tx *gorm.DB, movement domain.Movement) (domain.Movement, error) {
	var isLocalTx bool
	if tx == nil {
		isLocalTx = true
		tx = r.db.WithContext(ctx).Begin()
		defer tx.Rollback()
	}

	userID := ctx.Value(authentication.UserID).(string)
	now := time.Now()
	id := uuid.New()

	movement.ID = &id
	movement.DateCreate = now
	movement.DateUpdate = now
	movement.UserID = userID

	dbMovement := FromMovementDomain(movement)

	if err := tx.WithContext(ctx).Create(&dbMovement).Error; err != nil {
		return domain.Movement{}, fmt.Errorf("error creating movement: %w: %s", ErrDatabaseError, err.Error())
	}

	if isLocalTx {
		if err := tx.Commit().Error; err != nil {
			return domain.Movement{}, fmt.Errorf("error committing transaction: %w: %s", ErrDatabaseError, err.Error())
		}
	}

	return dbMovement.ToDomain(), nil
}

func (r *MovementRepository) FindByID(ctx context.Context, id uuid.UUID) (domain.Movement, error) {
	var dbModel MovementDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	if err := query.First(&dbModel, fmt.Sprintf("%s.id = ?", tableName), id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.Movement{}, fmt.Errorf("error finding movement: %w: %s", ErrMovementNotFound, err.Error())
		}
		return domain.Movement{}, fmt.Errorf("error finding movement: %w: %s", ErrDatabaseError, err.Error())
	}

	return dbModel.ToDomain(), nil
}

func (r *MovementRepository) FindByIDForUpdate(ctx context.Context, tx *gorm.DB, id uuid.UUID) (domain.Movement, error) {
	var dbModel MovementDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, tx.Clauses(clause.Locking{Strength: "UPDATE"}), tableName)
	query = r.appendPreloads(query)

	if err := query.First(&dbModel, fmt.Sprintf("%s.id = ?", tableName), id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.Movement{}, fmt.Errorf("error finding movement: %w: %s", ErrMovementNotFound, err.Error())
		}
		return domain.Movement{}, fmt.Errorf("error finding movement: %w: %s", ErrDatabaseError, err.Error())
	}

	return dbModel.ToDomain(), nil
}

func (r *MovementRepository) FindByPairIDForUpdate(ctx context.Context, tx *gorm.DB, pairID uuid.UUID) (domain.MovementList, error) {
	var dbModel MovementDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, tx.Clauses(clause.Locking{Strength: "UPDATE"}), tableName)
	query = r.appendPreloads(query)

	var dbMovements []MovementDB
	err := query.Where(fmt.Sprintf("%s.pair_id = ?", tableName), pairID).
		Order(fmt.Sprintf("%s.id", tableName)).
		Find(&dbMovements).Error
	if err != nil {
		return domain.MovementList{}, fmt.Errorf("error finding movements by pair id: %w: %s", ErrDatabaseError, err.Error())
	}

	movements := make(domain.MovementList, len(dbMovements))
	for i, dbMovement := range dbMovements {
		movements[i] = dbMovement.ToDomain()
	}

	return movements, nil
}

func (r *MovementRepository) FindByInstallmentGroupFromNumber(ctx context.Context, groupID uuid.UUID, fromNumber int) (domain.MovementList, error) {
	var dbModel MovementDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	var dbMovements []MovementDB
	err := query.Where(fmt.Sprintf("%s.installment_group_id = ? AND %s.installment_number >= ?", tableName, tableName), groupID, fromNumber).
		Order(fmt.Sprintf("%s.installment_number ASC", tableName)).
		Find(&dbMovements).Error
	if err != nil {
		return domain.MovementList{}, fmt.Errorf("error finding movements by installment group: %w: %s", ErrDatabaseError, err.Error())
	}

	movements := make(domain.MovementList, len(dbMovements))
	for i, dbMovement := range dbMovements {
		movements[i] = dbMovement.ToDomain()
	}

	return movements, nil
}

func (r *MovementRepository) FindByPeriod(ctx context.Context, period domain.Period) (domain.MovementList, error) {
	var dbModel MovementDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	var dbMovements []MovementDB
	err := query.Where(fmt.Sprintf("%s.date BETWEEN ? AND ?", tableName), period.From, period.To).
		Where(fmt.Sprintf("%s.type_payment NOT IN ?", tableName), []domain.TypePayment{
			domain.TypePaymentCreditCard,
			domain.TypePaymentInvoiceRemainder,
		}).
		Find(&dbMovements).Error
	if err != nil {
		return domain.MovementList{}, fmt.Errorf("error finding movements by period: %w: %s", ErrDatabaseError, err.Error())
	}

	movements := make(domain.MovementList, len(dbMovements))
	for i, dbMovement := range dbMovements {
		movements[i] = dbMovement.ToDomain()
	}

	return movements, nil
}

func (r *MovementRepository) UpdateIsPaid(ctx context.Context, tx *gorm.DB, id uuid.UUID, movement domain.Movement) (domain.Movement, error) {
	var isLocalTx bool
	if tx == nil {
		isLocalTx = true
		tx = r.db.WithContext(ctx).Begin()
		defer tx.Rollback()
	}

	userID := ctx.Value(authentication.UserID).(string)
	now := time.Now()

	result := tx.Model(&MovementDB{}).
		Where("id = ? AND user_id = ?", id, userID).
		Updates(map[string]interface{}{
			"is_paid":     movement.IsPaid,
			"date_update": now,
		})

	if err := result.Error; err != nil {
		return domain.Movement{}, fmt.Errorf("error updating movement: %w: %s", ErrDatabaseError, err.Error())
	}

	if result.RowsAffected == 0 {
		return domain.Movement{}, fmt.Errorf("error updating movement: %w", ErrMovementNotFound)
	}

	if isLocalTx {
		if err := tx.Commit().Error; err != nil {
			return domain.Movement{}, fmt.Errorf("error committing transaction: %w: %s", ErrDatabaseError, err.Error())
		}
	}

	return movement, nil
}

func (r *MovementRepository) Update(ctx context.Context, tx *gorm.DB, id uuid.UUID, movement domain.Movement) (domain.Movement, error) {
	var isLocalTx bool
	if tx == nil {
		isLocalTx = true
		tx = r.db.WithContext(ctx).Begin()
		defer tx.Rollback()
	}

	userID := ctx.Value(authentication.UserID).(string)
	now := time.Now()

	movement.DateUpdate = now
	dbMovement := FromMovementDomain(movement)

	columns := []string{"description", "amount_cents", "date", "wallet_id", "category_id", "sub_category_id", "type_payment", "recurrent_id", "date_update"}
	if movement.CreditCardInfo != nil && movement.CreditCardInfo.InvoiceID != nil {
		columns = append(columns, "invoice_id")
	}

	result := tx.Model(&MovementDB{}).
		Where("id = ? AND user_id = ?", id, userID).
		Select(columns).
		Updates(dbMovement)

	if err := result.Error; err != nil {
		return domain.Movement{}, fmt.Errorf("error updating movement: %w: %s", ErrDatabaseError, err.Error())
	}

	if result.RowsAffected == 0 {
		return domain.Movement{}, fmt.Errorf("error updating movement: %w", ErrMovementNotFound)
	}

	if isLocalTx {
		if err := tx.Commit().Error; err != nil {
			return domain.Movement{}, fmt.Errorf("error committing transaction: %w: %s", ErrDatabaseError, err.Error())
		}
	}

	updated := dbMovement.ToDomain()
	updated.ID = &id
	return updated, nil
}

func (r *MovementRepository) FindByRecurrentIDAndMonth(ctx context.Context, recurrentID uuid.UUID, month time.Time) (*domain.Movement, error) {
	var dbModel MovementDB
	tableName := dbModel.TableName()

	firstDay := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC)
	lastDay := firstDay.AddDate(0, 1, -1)

	query := BuildBaseQuery(ctx, r.db, tableName)
	err := query.
		Where(fmt.Sprintf("%s.recurrent_id = ? AND %s.date BETWEEN ? AND ?", tableName, tableName), recurrentID, firstDay, lastDay).
		First(&dbModel).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding movement by recurrent id and month: %w: %s", ErrDatabaseError, err.Error())
	}

	m := dbModel.ToDomain()
	return &m, nil
}

func (r *MovementRepository) UpdateStatementLink(ctx context.Context, tx *gorm.DB, id uuid.UUID, movement domain.Movement) (domain.Movement, error) {
	var isLocalTx bool
	if tx == nil {
		isLocalTx = true
		tx = r.db.WithContext(ctx).Begin()
		defer tx.Rollback()
	}

	userID := ctx.Value(authentication.UserID).(string)
	now := time.Now()

	fields := map[string]interface{}{
		"description":  movement.Description,
		"amount_cents": movement.Amount,
		"date":         movement.Date,
		"wallet_id":    movement.WalletID,
		"is_paid":      true,
		"date_update":  now,
	}
	if movement.IdempotencyHash != nil {
		fields["idempotency_hash"] = *movement.IdempotencyHash
	}

	result := tx.Model(&MovementDB{}).
		Where("id = ? AND user_id = ?", id, userID).
		Updates(fields)

	if err := result.Error; err != nil {
		return domain.Movement{}, fmt.Errorf("error updating movement statement link: %w: %s", ErrDatabaseError, err.Error())
	}
	if result.RowsAffected == 0 {
		return domain.Movement{}, fmt.Errorf("error updating movement: %w", ErrMovementNotFound)
	}

	if isLocalTx {
		if err := tx.Commit().Error; err != nil {
			return domain.Movement{}, fmt.Errorf("error committing transaction: %w: %s", ErrDatabaseError, err.Error())
		}
	}

	movement.DateUpdate = now
	return movement, nil
}

// FindInstallmentCandidatesByCreditCard devolve as parcelas já registradas no
// cartão informado que têm o mesmo total de parcelas — o conjunto de candidatos
// ao vínculo de série no import de fatura (AYD-004 §"Parcelas já registradas no
// app"). Quem decide o vínculo é o matcher, comparando valor e raiz da descrição.
//
// O credit_card_id não mora em movements: vem da fatura à qual a parcela está
// parenteada, daí o join com invoices. O recorte por installment_group_id NOT
// NULL restringe às séries e casa com o índice parcial
// idx_movements_installment_group (migration 027).
func (r *MovementRepository) FindInstallmentCandidatesByCreditCard(
	ctx context.Context,
	creditCardID uuid.UUID,
	totalInstallments int,
) (domain.MovementList, error) {
	var dbModel MovementDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	var dbMovements []MovementDB
	err := query.
		Joins(fmt.Sprintf("JOIN invoices ON invoices.id = %s.invoice_id", tableName)).
		Where("invoices.credit_card_id = ?", creditCardID).
		Where(fmt.Sprintf("%s.installment_group_id IS NOT NULL", tableName)).
		Where(fmt.Sprintf("%s.total_installments = ?", tableName), totalInstallments).
		Order(fmt.Sprintf("%s.installment_number ASC", tableName)).
		Find(&dbMovements).Error
	if err != nil {
		return domain.MovementList{}, fmt.Errorf("error finding installment candidates: %w: %s", ErrDatabaseError, err.Error())
	}

	movements := make(domain.MovementList, len(dbMovements))
	for i, dbMovement := range dbMovements {
		movements[i] = dbMovement.ToDomain()
	}

	return movements, nil
}

// UpdateAmount atualiza **apenas** o valor de um movimento.
//
// Estreito de propósito: o vínculo de parcela do import de fatura corrige quanto
// o banco de fato cobrou naquela competência, e nada mais. UpdateStatementLink
// não serve — ele sobrescreve descrição, data e carteira e ainda força
// is_paid = true (AYD-004 §"Semântica do vínculo no confirm-invoice").
func (r *MovementRepository) UpdateAmount(ctx context.Context, tx *gorm.DB, id uuid.UUID, amount money.Cents) (domain.Movement, error) {
	var isLocalTx bool
	if tx == nil {
		isLocalTx = true
		tx = r.db.WithContext(ctx).Begin()
		defer tx.Rollback()
	}

	userID := ctx.Value(authentication.UserID).(string)
	now := time.Now()

	result := tx.Model(&MovementDB{}).
		Where("id = ? AND user_id = ?", id, userID).
		Updates(map[string]interface{}{
			"amount_cents": amount,
			"date_update":  now,
		})

	if err := result.Error; err != nil {
		return domain.Movement{}, fmt.Errorf("error updating movement amount: %w: %s", ErrDatabaseError, err.Error())
	}
	if result.RowsAffected == 0 {
		return domain.Movement{}, fmt.Errorf("error updating movement: %w", ErrMovementNotFound)
	}

	if isLocalTx {
		if err := tx.Commit().Error; err != nil {
			return domain.Movement{}, fmt.Errorf("error committing transaction: %w: %s", ErrDatabaseError, err.Error())
		}
	}

	return domain.Movement{ID: &id, Amount: amount, DateUpdate: now}, nil
}

func (r *MovementRepository) FindByPairID(ctx context.Context, pairID uuid.UUID) (domain.MovementList, error) {
	var dbModel MovementDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	var dbMovements []MovementDB
	err := query.Where(fmt.Sprintf("%s.pair_id = ?", tableName), pairID).Find(&dbMovements).Error
	if err != nil {
		return domain.MovementList{}, fmt.Errorf("error finding movements by pair id: %w: %s", ErrDatabaseError, err.Error())
	}

	movements := make(domain.MovementList, len(dbMovements))
	for i, dbMovement := range dbMovements {
		movements[i] = dbMovement.ToDomain()
	}

	return movements, nil
}

func (r *MovementRepository) appendPreloads(query *gorm.DB) *gorm.DB {
	return query.Preload("Category").Preload("SubCategory").Preload("Wallet").Preload("Invoice")
}

func (r *MovementRepository) FindByInvoiceID(ctx context.Context, invoiceID uuid.UUID) (domain.MovementList, error) {
	var dbModel MovementDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	var dbMovements []MovementDB
	err := query.Where(fmt.Sprintf("%s.invoice_id = ? AND %s.type_payment NOT IN ?", tableName, tableName), invoiceID, domain.InvoicePaymentTypes()).
		Find(&dbMovements).Error
	if err != nil {
		return domain.MovementList{}, fmt.Errorf("error finding movements by invoice id: %w: %s", ErrDatabaseError, err.Error())
	}

	movements := make(domain.MovementList, len(dbMovements))
	for i, dbMovement := range dbMovements {
		movements[i] = dbMovement.ToDomain()
	}

	return movements, nil
}

// FindByInvoiceIDs é a versão em lote de FindByInvoiceID, para quem precisa dos itens de
// várias Invoices de uma vez (ex.: o período multi-mês de /v2/dashboard/summary) sem uma
// query por fatura.
func (r *MovementRepository) FindByInvoiceIDs(ctx context.Context, invoiceIDs []uuid.UUID) (domain.MovementList, error) {
	if len(invoiceIDs) == 0 {
		return domain.MovementList{}, nil
	}

	var dbModel MovementDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	var dbMovements []MovementDB
	err := query.Where(fmt.Sprintf("%s.invoice_id IN ? AND %s.type_payment NOT IN ?", tableName, tableName), invoiceIDs, domain.InvoicePaymentTypes()).
		Find(&dbMovements).Error
	if err != nil {
		return domain.MovementList{}, fmt.Errorf("error finding movements by invoice ids: %w: %s", ErrDatabaseError, err.Error())
	}

	movements := make(domain.MovementList, len(dbMovements))
	for i, dbMovement := range dbMovements {
		movements[i] = dbMovement.ToDomain()
	}

	return movements, nil
}

func (r *MovementRepository) Delete(ctx context.Context, tx *gorm.DB, id uuid.UUID) error {
	var isLocalTx bool
	if tx == nil {
		isLocalTx = true
		tx = r.db.WithContext(ctx).Begin()
		defer tx.Rollback()
	}

	userID := ctx.Value(authentication.UserID).(string)

	result := tx.WithContext(ctx).
		Where("id = ? AND user_id = ?", id, userID).
		Delete(&MovementDB{})

	if err := result.Error; err != nil {
		return fmt.Errorf("error deleting movement: %w: %s", ErrDatabaseError, err.Error())
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("error deleting movement: %w", ErrMovementNotFound)
	}

	if isLocalTx {
		if err := tx.Commit().Error; err != nil {
			return fmt.Errorf("error committing transaction: %w: %s", ErrDatabaseError, err.Error())
		}
	}

	return nil
}

func (r *MovementRepository) DeleteByInvoiceID(ctx context.Context, tx *gorm.DB, invoiceID uuid.UUID) error {
	var isLocalTx bool
	if tx == nil {
		isLocalTx = true
		tx = r.db.WithContext(ctx).Begin()
		defer tx.Rollback()
	}

	userID := ctx.Value(authentication.UserID).(string)

	result := tx.WithContext(ctx).
		Where("invoice_id = ? AND type_payment = ? AND user_id = ?", invoiceID, domain.TypePaymentInvoicePayment, userID).
		Delete(&MovementDB{})

	if err := result.Error; err != nil {
		return fmt.Errorf("error deleting movements by invoice id: %w: %s", ErrDatabaseError, err.Error())
	}

	if isLocalTx {
		if err := tx.Commit().Error; err != nil {
			return fmt.Errorf("error committing transaction: %w: %s", ErrDatabaseError, err.Error())
		}
	}

	return nil
}

func (r *MovementRepository) PayByInvoiceID(ctx context.Context, tx *gorm.DB, invoiceID uuid.UUID) error {
	var isLocalTx bool
	if tx == nil {
		isLocalTx = true
		tx = r.db.WithContext(ctx).Begin()
		defer tx.Rollback()
	}

	userID := ctx.Value(authentication.UserID).(string)
	now := time.Now()

	result := tx.Model(&MovementDB{}).
		Where("invoice_id = ? AND user_id = ? AND type_payment NOT IN ?", invoiceID, userID, append(domain.InvoicePaymentTypes(), domain.TypePaymentInvoiceRemainder)).
		Updates(map[string]interface{}{
			"is_paid":     true,
			"date_update": now,
		})

	if err := result.Error; err != nil {
		return fmt.Errorf("error paying movements by invoice id: %w: %s", ErrDatabaseError, err.Error())
	}

	if isLocalTx {
		if err := tx.Commit().Error; err != nil {
			return fmt.Errorf("error committing transaction: %w: %s", ErrDatabaseError, err.Error())
		}
	}

	return nil
}

func (r *MovementRepository) FindInvoicePaymentByInvoiceID(ctx context.Context, invoiceID uuid.UUID) (domain.Movement, error) {
	var dbModel MovementDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	if err := query.Where(fmt.Sprintf("%s.invoice_id = ? AND %s.type_payment = ?", tableName, tableName), invoiceID, domain.TypePaymentInvoicePayment).
		First(&dbModel).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.Movement{}, fmt.Errorf("error finding invoice payment movement: %w: %s", ErrMovementNotFound, err.Error())
		}
		return domain.Movement{}, fmt.Errorf("error finding invoice payment movement: %w: %s", ErrDatabaseError, err.Error())
	}

	return dbModel.ToDomain(), nil
}

func (r *MovementRepository) FindAdvancePaymentsByInvoiceIDs(ctx context.Context, invoiceIDs []uuid.UUID) (domain.MovementList, error) {
	if len(invoiceIDs) == 0 {
		return domain.MovementList{}, nil
	}

	var dbModel MovementDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)

	var dbMovements []MovementDB
	err := query.
		Where(fmt.Sprintf("%s.invoice_id IN ? AND %s.type_payment = ?", tableName, tableName), invoiceIDs, domain.TypePaymentInvoiceAdvancePayment).
		Order(fmt.Sprintf("%s.date ASC, %s.date_create ASC", tableName, tableName)).
		Find(&dbMovements).Error
	if err != nil {
		return domain.MovementList{}, fmt.Errorf("error finding advance payments by invoice ids: %w: %s", ErrDatabaseError, err.Error())
	}

	movements := make(domain.MovementList, len(dbMovements))
	for i, dbMovement := range dbMovements {
		movements[i] = dbMovement.ToDomain()
	}

	return movements, nil
}

func (r *MovementRepository) RevertPayByInvoiceID(ctx context.Context, tx *gorm.DB, invoiceID uuid.UUID) error {
	var isLocalTx bool
	if tx == nil {
		isLocalTx = true
		tx = r.db.WithContext(ctx).Begin()
		defer tx.Rollback()
	}

	userID := ctx.Value(authentication.UserID).(string)
	now := time.Now()

	result := tx.Model(&MovementDB{}).
		Where("invoice_id = ? AND user_id = ? AND type_payment NOT IN ?", invoiceID, userID, append(domain.InvoicePaymentTypes(), domain.TypePaymentInvoiceRemainder)).
		Updates(map[string]interface{}{
			"is_paid":     false,
			"date_update": now,
		})

	if err := result.Error; err != nil {
		return fmt.Errorf("error reverting pay for movements by invoice id: %w: %s", ErrDatabaseError, err.Error())
	}

	if isLocalTx {
		if err := tx.Commit().Error; err != nil {
			return fmt.Errorf("error committing transaction: %w: %s", ErrDatabaseError, err.Error())
		}
	}

	return nil
}

func (r *MovementRepository) FindAllByUserID(ctx context.Context) ([]domain.Movement, error) {
	var dbModel MovementDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	var dbModels []MovementDB
	if err := query.Order(fmt.Sprintf("%s.date DESC", tableName)).Find(&dbModels).Error; err != nil {
		return nil, fmt.Errorf("error finding all movements: %w: %s", ErrDatabaseError, err.Error())
	}

	movements := make([]domain.Movement, len(dbModels))
	for i, m := range dbModels {
		movements[i] = m.ToDomain()
	}

	return movements, nil
}

func (r *MovementRepository) FindAllByRecurrentID(ctx context.Context, recurrentID uuid.UUID) (domain.MovementList, error) {
	var dbModels []MovementDB
	var dbModel MovementDB
	tableName := dbModel.TableName()

	query := BuildBaseQuery(ctx, r.db, tableName)
	query = r.appendPreloads(query)

	err := query.
		Where(fmt.Sprintf("%s.recurrent_id = ?", tableName), recurrentID).
		Find(&dbModels).Error
	if err != nil {
		return nil, fmt.Errorf("error finding movements by recurrent: %w: %s", ErrDatabaseError, err.Error())
	}

	result := make(domain.MovementList, len(dbModels))
	for i, m := range dbModels {
		result[i] = m.ToDomain()
	}
	return result, nil
}

func (r *MovementRepository) DeleteAllByRecurrentID(ctx context.Context, tx *gorm.DB, recurrentID uuid.UUID) error {
	db := r.db
	if tx != nil {
		db = tx
	}

	err := db.WithContext(ctx).
		Where("recurrent_id = ?", recurrentID).
		Delete(&MovementDB{}).Error
	if err != nil {
		return fmt.Errorf("error deleting movements by recurrent: %w: %s", ErrDatabaseError, err.Error())
	}

	return nil
}

func (r *MovementRepository) ReassignRecurrentID(ctx context.Context, tx *gorm.DB, fromID, toID uuid.UUID) error {
	db := r.db
	if tx != nil {
		db = tx
	}

	err := db.WithContext(ctx).
		Model(&MovementDB{}).
		Where("recurrent_id = ?", fromID).
		Update("recurrent_id", toID).Error
	if err != nil {
		return fmt.Errorf("error reassigning movements recurrent: %w: %s", ErrDatabaseError, err.Error())
	}

	return nil
}

func (r *MovementRepository) ReassignRecurrentIDFrom(ctx context.Context, tx *gorm.DB, fromID, toID uuid.UUID, from time.Time) error {
	db := r.db
	if tx != nil {
		db = tx
	}

	userID := ctx.Value(authentication.UserID).(string)
	err := db.WithContext(ctx).
		Model(&MovementDB{}).
		Where("recurrent_id = ? AND user_id = ? AND date >= ?", fromID, userID, from).
		Update("recurrent_id", toID).Error
	if err != nil {
		return fmt.Errorf("error reassigning following movements recurrent: %w: %s", ErrDatabaseError, err.Error())
	}

	return nil
}

func (r *MovementRepository) DeleteAllByUserID(ctx context.Context, tx *gorm.DB, userID string) error {
	db := r.db
	if tx != nil {
		db = tx
	}

	err := db.WithContext(ctx).
		Where("user_id = ?", userID).
		Delete(&MovementDB{}).Error
	if err != nil {
		return fmt.Errorf("error deleting movements: %w: %s", ErrDatabaseError, err.Error())
	}

	return nil
}

type UnpaidMovement struct {
	ID          string `gorm:"column:id"`
	Description string `gorm:"column:description"`
	UserID      string `gorm:"column:user_id"`
}

func (r *MovementRepository) FindUnpaidByDate(ctx context.Context, date time.Time) ([]UnpaidMovement, error) {
	startOfDay := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	endOfDay := time.Date(date.Year(), date.Month(), date.Day(), 23, 59, 59, 999999999, time.UTC)

	var results []UnpaidMovement
	err := r.db.WithContext(ctx).
		Model(&MovementDB{}).
		Select("id, description, user_id").
		Where("date BETWEEN ? AND ?", startOfDay, endOfDay).
		Where("is_paid = ?", false).
		Find(&results).Error
	if err != nil {
		return nil, fmt.Errorf("error finding unpaid movements by date: %w: %s", ErrDatabaseError, err.Error())
	}

	return results, nil
}

func (r *MovementRepository) CountByUserIDAndMonth(ctx context.Context, year int, month time.Month) (int64, error) {
	userID := authentication.UserIDFromContext(ctx)
	if userID == "" {
		return 0, fmt.Errorf("error counting movements: %w: user_id not found in context", ErrDatabaseError)
	}

	firstDayOfMonth := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	lastDayOfMonth := firstDayOfMonth.AddDate(0, 1, -1).Add(23*time.Hour + 59*time.Minute + 59*time.Second)

	var count int64
	err := r.db.WithContext(ctx).
		Model(&MovementDB{}).
		Where("user_id = ?", userID).
		Where("date BETWEEN ? AND ?", firstDayOfMonth, lastDayOfMonth).
		Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("error counting movements: %w: %s", ErrDatabaseError, err.Error())
	}

	return count, nil
}

func (r *MovementRepository) FindExistingHashes(ctx context.Context, userID string, hashes []string) (map[string]bool, error) {
	if len(hashes) == 0 {
		return map[string]bool{}, nil
	}

	var results []struct {
		IdempotencyHash string `gorm:"column:idempotency_hash"`
	}

	err := r.db.WithContext(ctx).
		Model(&MovementDB{}).
		Select("idempotency_hash").
		Where("user_id = ? AND idempotency_hash IN ?", userID, hashes).
		Find(&results).Error
	if err != nil {
		return nil, fmt.Errorf("error finding existing hashes: %w: %s", ErrDatabaseError, err.Error())
	}

	existing := make(map[string]bool, len(results))
	for _, r := range results {
		existing[r.IdempotencyHash] = true
	}

	return existing, nil
}

func (r *MovementRepository) FindRecentCategorizedByNormalizedDescription(
	ctx context.Context,
	normalizedDesc string,
) (*uuid.UUID, *uuid.UUID, error) {
	userID := ctx.Value(authentication.UserID).(string)

	var result struct {
		CategoryID    *uuid.UUID `gorm:"column:category_id"`
		SubCategoryID *uuid.UUID `gorm:"column:sub_category_id"`
	}

	db := r.db.WithContext(ctx).
		Raw(`
			SELECT category_id, sub_category_id
			FROM movements
			WHERE user_id = ?
			  AND category_id IS NOT NULL
			  AND category_id::text NOT IN (?, ?)
			  AND lower(regexp_replace(description, '[^a-zA-Z0-9 ]', '', 'g')) LIKE '%' || ? || '%'
			GROUP BY category_id, sub_category_id
			ORDER BY COUNT(*) DESC
			LIMIT 1
		`, userID, domain.UncategorizedCategoryID, domain.UncategorizedIncomeCategoryID, normalizedDesc).
		Scan(&result)

	if db.Error != nil {
		return nil, nil, fmt.Errorf("error finding categorized movement by description: %w: %s", ErrDatabaseError, db.Error.Error())
	}

	return result.CategoryID, result.SubCategoryID, nil
}
