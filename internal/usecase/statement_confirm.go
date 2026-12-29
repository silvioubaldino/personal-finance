package usecase

import (
	"context"
	"errors"
	"fmt"
	"personal-finance/internal/domain/money"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/repository"
	"personal-finance/pkg/metrics"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const defaultImportLockWait = 10 * time.Second

type (
	StatementImportStore interface {
		Savepoint(ctx context.Context, tx *gorm.DB, fn func(tx *gorm.DB) error) error
		LockAccount(ctx context.Context, tx *gorm.DB, kind domain.ImportKind, accountID uuid.UUID, wait time.Duration) error

		FindCreditCard(ctx context.Context, tx *gorm.DB, id uuid.UUID) (domain.CreditCard, error)
		FindWallet(ctx context.Context, tx *gorm.DB, id uuid.UUID) (domain.Wallet, error)
		FindExistingHashes(ctx context.Context, tx *gorm.DB, hashes []string) (map[string]bool, error)
		CountMovementsInMonth(ctx context.Context, tx *gorm.DB, year int, month time.Month) (int64, error)
		FindInstallments(ctx context.Context, tx *gorm.DB, keys []domain.InstallmentKey, forUpdate bool) (domain.MovementList, error)
		FindCardInvoices(ctx context.Context, tx *gorm.DB, creditCardID uuid.UUID, from, to time.Time, ids []uuid.UUID) ([]domain.Invoice, error)
		FindOccurrences(ctx context.Context, tx *gorm.DB, keys []domain.OccurrenceKey) (domain.MovementList, error)

		LockInvoices(ctx context.Context, tx *gorm.DB, ids []uuid.UUID) ([]domain.Invoice, error)
		LockPaymentInvoices(ctx context.Context, tx *gorm.DB, ids []uuid.UUID) ([]domain.Invoice, error)
		LockCreditCards(ctx context.Context, tx *gorm.DB, ids []uuid.UUID) error
		LockWallets(ctx context.Context, tx *gorm.DB, ids []uuid.UUID) error

		InsertInvoices(ctx context.Context, tx *gorm.DB, invoices []domain.Invoice) error
		InsertMovements(ctx context.Context, tx *gorm.DB, movements domain.MovementList) error
		UpdateMovementAmounts(ctx context.Context, tx *gorm.DB, amounts map[uuid.UUID]money.Cents) error
		UpdateStatementLinks(ctx context.Context, tx *gorm.DB, movements domain.MovementList) error
		AddInvoiceAmounts(ctx context.Context, tx *gorm.DB, deltas map[uuid.UUID]money.Cents) error
		AddCreditLimit(ctx context.Context, tx *gorm.DB, creditCardID uuid.UUID, delta money.Cents) (money.Cents, error)
		AddWalletBalances(ctx context.Context, tx *gorm.DB, deltas map[uuid.UUID]money.Cents) error
	}

	StatementPlanLimits interface {
		MovementUsageLimited(ctx context.Context) (bool, error)
		CheckMovementUsage(used int64) error
	}

	StatementPaymentInvoices func(tx *gorm.DB) StatementInvoiceUseCase

	StatementOption func(*StatementUseCase)
)

func WithImportLockWait(wait time.Duration) StatementOption {
	return func(u *StatementUseCase) {
		u.lockWait = wait
	}
}

func (u *StatementUseCase) LockImport(ctx context.Context, kind domain.ImportKind, accountID uuid.UUID) error {
	return u.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		return u.lockImport(ctx, tx, kind, accountID)
	})
}

func (u *StatementUseCase) lockImport(ctx context.Context, tx *gorm.DB, kind domain.ImportKind, accountID uuid.UUID) error {
	start := time.Now()
	err := u.importStore.LockAccount(ctx, tx, kind, accountID, u.lockWait)
	metrics.RecordImportLockWait(ctx, string(kind), time.Since(start))
	if errors.Is(err, repository.ErrLockNotAvailable) {
		return fmt.Errorf("lock import account: %w", ErrImportInProgress)
	}
	if err != nil {
		return fmt.Errorf("lock import account: %w", err)
	}
	return nil
}

func (u *StatementUseCase) confirmAtomically(
	ctx context.Context,
	kind domain.ImportKind,
	accountID uuid.UUID,
	lines int,
	confirm func(ctx context.Context, tx *gorm.DB) (domain.StatementConfirmResult, error),
) (domain.StatementConfirmResult, error) {
	start := time.Now()
	defer func() { metrics.RecordImportConfirm(ctx, string(kind), lines, time.Since(start)) }()

	deferredCtx, flush := metrics.WithDeferred(ctx)

	var result domain.StatementConfirmResult
	err := u.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		if err := u.lockImport(ctx, tx, kind, accountID); err != nil {
			return err
		}

		var err error
		result, err = confirm(deferredCtx, tx)
		return err
	})
	if err != nil {
		return domain.StatementConfirmResult{}, err
	}

	flush()
	return result, nil
}
