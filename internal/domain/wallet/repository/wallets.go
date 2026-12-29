package repository

import (
	"context"
	"fmt"
	"personal-finance/internal/domain/money"
	"time"

	"personal-finance/internal/model"
	"personal-finance/internal/plataform/authentication"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository interface {
	RecalculateBalance(ctx context.Context, walletID *uuid.UUID) error
	Add(ctx context.Context, wallet model.Wallet) (model.Wallet, error)
	FindAll(ctx context.Context) ([]model.Wallet, error)
	FindByID(ctx context.Context, id *uuid.UUID) (model.Wallet, error)
	Update(ctx context.Context, id *uuid.UUID, wallet model.Wallet) (model.Wallet, error)
	Delete(ctx context.Context, id *uuid.UUID) error
	AddBalance(ctx context.Context, tx *gorm.DB, walletID *uuid.UUID, delta money.Cents) error
}

type PgRepository struct {
	Gorm *gorm.DB
}

func NewPgRepository(gorm *gorm.DB) Repository {
	return PgRepository{Gorm: gorm}
}

func (p PgRepository) RecalculateBalance(ctx context.Context, walletID *uuid.UUID) error {
	userID := ctx.Value(authentication.UserID).(string)

	return p.Gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var wallet model.Wallet
		locked := tx.Clauses(clause.Locking{Strength: "NO KEY UPDATE"}).Where("user_id=?", userID).First(&wallet, walletID)
		if err := locked.Error; err != nil {
			return err
		}

		var recalculatedBalance money.Cents
		result := tx.
			Table("movements").
			Where(fmt.Sprintf("%s.user_id=?", "movements"), userID).
			Select("CAST(COALESCE(sum(amount_cents), 0) AS BIGINT) as balance").
			Where("wallet_id=?", walletID).
			Where("date BETWEEN ? AND ?", wallet.InitialDate, time.Now()).
			Where("is_paid = ?", true).
			Scan(&recalculatedBalance)
		if err := result.Error; err != nil {
			return fmt.Errorf("repository error: %w", err)
		}

		return tx.Model(&model.Wallet{}).
			Where("id = ? AND user_id = ?", walletID, userID).
			Updates(map[string]interface{}{
				"balance_cents": wallet.InitialBalance + recalculatedBalance,
				"date_update":   time.Now(),
			}).Error
	})
}

func (p PgRepository) Add(ctx context.Context, wallet model.Wallet) (model.Wallet, error) {
	userID := ctx.Value(authentication.UserID).(string)
	now := time.Now()
	id := uuid.New()

	wallet.ID = &id
	wallet.DateCreate = now
	wallet.DateUpdate = now
	if wallet.InitialDate.IsZero() {
		wallet.InitialDate = now
	}
	wallet.UserID = userID
	wallet.Balance = wallet.InitialBalance
	result := p.Gorm.Create(&wallet)
	if err := result.Error; err != nil {
		return model.Wallet{}, err
	}
	return wallet, nil
}

func (p PgRepository) FindAll(ctx context.Context) ([]model.Wallet, error) {
	userID := ctx.Value(authentication.UserID).(string)
	var wallets []model.Wallet
	result := p.Gorm.Where("user_id=?", userID).Order("description").Find(&wallets)
	if err := result.Error; err != nil {
		return []model.Wallet{}, err
	}
	return wallets, nil
}

func (p PgRepository) FindByID(ctx context.Context, id *uuid.UUID) (model.Wallet, error) {
	var wallet model.Wallet
	userID := ctx.Value(authentication.UserID).(string)
	result := p.Gorm.Where("user_id=?", userID).First(&wallet, id)
	if err := result.Error; err != nil {
		return model.Wallet{}, err
	}
	return wallet, nil
}

func (p PgRepository) Update(ctx context.Context, id *uuid.UUID, wallet model.Wallet) (model.Wallet, error) {
	w, err := p.FindByID(ctx, id)
	if err != nil {
		return model.Wallet{}, err
	}
	if wallet.Description != "" {
		w.Description = wallet.Description
	}
	columns := map[string]interface{}{}
	if wallet.Balance != w.Balance && wallet.Balance != 0 {
		w.Balance = wallet.Balance
		columns["balance_cents"] = w.Balance
	}
	var shouldRecalculate bool
	if wallet.InitialBalance != w.InitialBalance && wallet.InitialBalance != 0 {
		w.InitialBalance = wallet.InitialBalance
		shouldRecalculate = true
	}
	if wallet.InitialDate != w.InitialDate && !wallet.InitialDate.IsZero() {
		w.InitialDate = wallet.InitialDate
		shouldRecalculate = true
	}
	w.DateUpdate = time.Now()
	columns["description"] = w.Description
	columns["initial_balance_cents"] = w.InitialBalance
	columns["initial_date"] = w.InitialDate
	columns["date_update"] = w.DateUpdate
	result := p.Gorm.Model(&model.Wallet{}).Where("id = ? AND user_id = ?", id, w.UserID).Updates(columns)

	if shouldRecalculate {
		if err := p.RecalculateBalance(ctx, id); err != nil {
			return model.Wallet{}, err
		}
	}

	if result.Error != nil {
		return model.Wallet{}, result.Error
	}
	return w, nil
}

func (p PgRepository) Delete(ctx context.Context, id *uuid.UUID) error {
	userID := ctx.Value(authentication.UserID).(string)
	if err := p.Gorm.Where("user_id = ?", userID).Delete(&model.Wallet{}, id).Error; err != nil {
		return err
	}
	return nil
}

func (p PgRepository) AddBalance(ctx context.Context, tx *gorm.DB, walletID *uuid.UUID, delta money.Cents) error {
	userID := ctx.Value(authentication.UserID).(string)
	result := tx.Model(&model.Wallet{}).
		Where("id = ? AND user_id = ?", walletID, userID).
		Updates(map[string]interface{}{
			"balance_cents": gorm.Expr("COALESCE(balance_cents, 0) + ?", delta),
			"date_update":   time.Now(),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
