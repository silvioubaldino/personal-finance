package usecase

import (
	"context"
	"maps"
	"personal-finance/internal/domain/money"
	"testing"
	"time"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type passthroughTx struct{}

func (passthroughTx) WithTransaction(_ context.Context, fn func(tx *gorm.DB) error) error {
	return fn(nil)
}

type fakeImportStore struct {
	card         domain.CreditCard
	cardErr      error
	existing     map[string]bool
	invoices     []domain.Invoice
	installments domain.MovementList
	occurrences  domain.MovementList
	count        int64
	insertErr    error
	lockErr      error

	concurrentLimitDelta money.Cents

	hashesAsked   []string
	movements     domain.MovementList
	newInvoices   []domain.Invoice
	amounts       map[uuid.UUID]money.Cents
	links         domain.MovementList
	invoiceDeltas map[uuid.UUID]money.Cents
	walletDeltas  map[uuid.UUID]money.Cents
	limitDelta    money.Cents
}

func (f *fakeImportStore) wroteNothing() bool {
	return len(f.movements)+len(f.newInvoices)+len(f.amounts)+len(f.links)+len(f.invoiceDeltas)+len(f.walletDeltas) == 0 &&
		f.limitDelta == 0
}

func (f *fakeImportStore) Savepoint(_ context.Context, tx *gorm.DB, fn func(tx *gorm.DB) error) error {
	return fn(tx)
}

func (f *fakeImportStore) LockAccount(context.Context, *gorm.DB, domain.ImportKind, uuid.UUID, time.Duration) error {
	return f.lockErr
}

func (f *fakeImportStore) FindCreditCard(context.Context, *gorm.DB, uuid.UUID) (domain.CreditCard, error) {
	return f.card, f.cardErr
}

func (f *fakeImportStore) FindWallet(_ context.Context, _ *gorm.DB, id uuid.UUID) (domain.Wallet, error) {
	return domain.Wallet{ID: &id}, nil
}

func (f *fakeImportStore) FindExistingHashes(_ context.Context, _ *gorm.DB, hashes []string) (map[string]bool, error) {
	f.hashesAsked = hashes
	found := map[string]bool{}
	for _, hash := range hashes {
		if f.existing[hash] {
			found[hash] = true
		}
	}
	return found, nil
}

func (f *fakeImportStore) CountMovementsInMonth(context.Context, *gorm.DB, int, time.Month) (int64, error) {
	return f.count, nil
}

func (f *fakeImportStore) FindInstallments(context.Context, *gorm.DB, []domain.InstallmentKey, bool) (domain.MovementList, error) {
	return f.installments, nil
}

func (f *fakeImportStore) FindCardInvoices(context.Context, *gorm.DB, uuid.UUID, time.Time, time.Time, []uuid.UUID) ([]domain.Invoice, error) {
	return f.invoices, nil
}

func (f *fakeImportStore) FindOccurrences(context.Context, *gorm.DB, []domain.OccurrenceKey) (domain.MovementList, error) {
	return f.occurrences, nil
}

func (f *fakeImportStore) LockInvoices(_ context.Context, _ *gorm.DB, ids []uuid.UUID) ([]domain.Invoice, error) {
	var locked []domain.Invoice
	for _, id := range ids {
		for _, invoice := range f.invoices {
			if *invoice.ID == id {
				locked = append(locked, invoice)
			}
		}
	}
	return locked, nil
}

func (f *fakeImportStore) LockPaymentInvoices(context.Context, *gorm.DB, []uuid.UUID) ([]domain.Invoice, error) {
	return f.invoices, nil
}

func (f *fakeImportStore) LockCreditCards(context.Context, *gorm.DB, []uuid.UUID) error { return nil }

func (f *fakeImportStore) LockWallets(context.Context, *gorm.DB, []uuid.UUID) error { return nil }

func (f *fakeImportStore) InsertInvoices(_ context.Context, _ *gorm.DB, invoices []domain.Invoice) error {
	f.newInvoices = append(f.newInvoices, invoices...)
	return nil
}

func (f *fakeImportStore) InsertMovements(_ context.Context, _ *gorm.DB, movements domain.MovementList) error {
	if f.insertErr != nil {
		return f.insertErr
	}
	f.movements = append(f.movements, movements...)
	return nil
}

func (f *fakeImportStore) UpdateMovementAmounts(_ context.Context, _ *gorm.DB, amounts map[uuid.UUID]money.Cents) error {
	f.amounts = maps.Clone(amounts)
	return nil
}

func (f *fakeImportStore) UpdateStatementLinks(_ context.Context, _ *gorm.DB, movements domain.MovementList) error {
	f.links = append(f.links, movements...)
	return nil
}

func (f *fakeImportStore) AddInvoiceAmounts(_ context.Context, _ *gorm.DB, deltas map[uuid.UUID]money.Cents) error {
	f.invoiceDeltas = maps.Clone(deltas)
	return nil
}

func (f *fakeImportStore) AddCreditLimit(_ context.Context, _ *gorm.DB, _ uuid.UUID, delta money.Cents) (money.Cents, error) {
	f.limitDelta += delta
	return f.card.CreditLimit + f.concurrentLimitDelta + f.limitDelta, nil
}

func (f *fakeImportStore) AddWalletBalances(_ context.Context, _ *gorm.DB, deltas map[uuid.UUID]money.Cents) error {
	if f.walletDeltas == nil {
		f.walletDeltas = map[uuid.UUID]money.Cents{}
	}
	for id, delta := range deltas {
		f.walletDeltas[id] += delta
	}
	return nil
}

func newConfirmUseCase(store *fakeImportStore, invoices *MockStatementInvoiceUseCase, limits StatementPlanLimits) *StatementUseCase {
	return NewStatementUseCase(nil, nil, &MockStatementMovementRepository{}, nil, limits, nil, nil, nil, nil,
		passthroughTx{}, store, func(*gorm.DB) StatementInvoiceUseCase { return invoices })
}

func cardInvoice(t *testing.T, id, cardID uuid.UUID, from, to string, paid bool) domain.Invoice {
	t.Helper()
	return domain.Invoice{
		ID: &id, CreditCardID: &cardID, IsPaid: paid,
		PeriodStart: mustParseDate(from), PeriodEnd: mustParseDate(to),
	}
}
