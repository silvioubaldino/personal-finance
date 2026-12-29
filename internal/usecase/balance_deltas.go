package usecase

import (
	"bytes"
	"context"
	"fmt"
	"personal-finance/internal/domain/money"
	"slices"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type (
	walletBalanceAdder interface {
		AddBalance(ctx context.Context, tx *gorm.DB, walletID *uuid.UUID, delta money.Cents) error
	}

	invoiceLocker interface {
		FindByIDForUpdate(ctx context.Context, tx *gorm.DB, id uuid.UUID) (domain.Invoice, error)
	}

	invoiceAmountAdder interface {
		AddAmount(ctx context.Context, tx *gorm.DB, id uuid.UUID, delta money.Cents) (domain.Invoice, error)
	}

	creditLimitAdder interface {
		UpdateLimitDelta(ctx context.Context, tx *gorm.DB, id uuid.UUID, delta money.Cents) (domain.CreditCard, error)
	}
)

type deltaSet map[uuid.UUID]money.Cents

func (d deltaSet) sortedIDs() []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(d))
	for id := range d {
		ids = append(ids, id)
	}
	sortIDs(ids)
	return ids
}

func sortIDs(ids []uuid.UUID) {
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
}

func (d deltaSet) addBalances(ctx context.Context, tx *gorm.DB, repo walletBalanceAdder) error {
	for _, id := range d.sortedIDs() {
		if d[id] == 0 {
			continue
		}
		if err := repo.AddBalance(ctx, tx, &id, d[id]); err != nil {
			return fmt.Errorf("error updating wallet balance: %w", err)
		}
	}
	return nil
}

type cardLedger struct {
	locked  map[uuid.UUID]domain.Invoice
	amounts deltaSet
	limits  deltaSet
}

func newCardLedger() *cardLedger {
	return &cardLedger{
		locked:  make(map[uuid.UUID]domain.Invoice),
		amounts: make(deltaSet),
		limits:  make(deltaSet),
	}
}

func (l *cardLedger) lock(ctx context.Context, tx *gorm.DB, repo invoiceLocker, ids ...uuid.UUID) error {
	sorted := slices.Clone(ids)
	sortIDs(sorted)
	for _, id := range slices.Compact(sorted) {
		if _, ok := l.locked[id]; ok {
			continue
		}
		invoice, err := repo.FindByIDForUpdate(ctx, tx, id)
		if err != nil {
			return fmt.Errorf("error finding invoice: %w", err)
		}
		l.locked[id] = invoice
	}
	return nil
}

func (l *cardLedger) apply(ctx context.Context, tx *gorm.DB, invoices invoiceAmountAdder, cards creditLimitAdder) error {
	for _, id := range l.amounts.sortedIDs() {
		if l.amounts[id] == 0 {
			continue
		}
		if _, err := invoices.AddAmount(ctx, tx, id, l.amounts[id]); err != nil {
			return fmt.Errorf("error updating invoice amount: %w", err)
		}
	}
	for _, id := range l.limits.sortedIDs() {
		if l.limits[id] == 0 {
			continue
		}
		if _, err := cards.UpdateLimitDelta(ctx, tx, id, l.limits[id]); err != nil {
			return fmt.Errorf("error updating credit card limit: %w", err)
		}
	}
	return nil
}
