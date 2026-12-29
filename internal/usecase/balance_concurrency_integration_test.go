package usecase_test

import (
	"context"
	"os"
	"personal-finance/internal/domain/money"
	"sync"
	"testing"
	"time"

	"personal-finance/internal/bootstrap/registry"
	"personal-finance/internal/domain"
	legacymovement "personal-finance/internal/domain/movement/repository"
	legacyrecurrent "personal-finance/internal/domain/recurrentmovement/repository"
	legacywallet "personal-finance/internal/domain/wallet/repository"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/internal/plataform/database"
	"personal-finance/internal/usecase"
	"personal-finance/pkg/log"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const parallelWrites = 20

var foodCategoryID = uuid.MustParse("45b027f4-1f24-4cc9-9719-ce5f51d2d624")

type balanceFixture struct {
	ctx       context.Context
	db        *gorm.DB
	reg       *registry.Registry
	movements usecase.Movement
	invoices  usecase.Invoice
	transfers usecase.Transfer
	walletID  uuid.UUID
	otherID   uuid.UUID
	cardID    uuid.UUID
	date      time.Time
}

func newBalanceFixture(t *testing.T) balanceFixture {
	t.Helper()
	dsn := os.Getenv("BALANCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BALANCE_TEST_DATABASE_URL não definida")
	}
	log.SetGlobalLogger(log.New(log.WithLevel("error")))
	require.NoError(t, database.RunMigrations(dsn, "file://../../db/migrations/"))
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(40)
	t.Cleanup(func() { _ = sqlDB.Close() })

	userID := "uid-balance-" + uuid.NewString()
	f := balanceFixture{
		ctx:      context.WithValue(context.Background(), authentication.UserID, userID), //nolint:staticcheck
		db:       db,
		reg:      registry.NewRegistry(db),
		walletID: uuid.New(),
		otherID:  uuid.New(),
		date:     time.Now().UTC().Truncate(24 * time.Hour),
	}

	require.NoError(t, db.Exec(`INSERT INTO users(id) VALUES (?)`, userID).Error)
	require.NoError(t, db.Exec(`INSERT INTO wallets(id, description, balance, user_id) VALUES (?, 'A', 10000, ?), (?, 'B', 10000, ?)`,
		f.walletID, userID, f.otherID, userID).Error)
	card, err := f.reg.GetCreditCardRepository().Add(f.ctx, nil, domain.CreditCard{
		Name: "Card", CreditLimit: 10000000, ClosingDay: 5, DueDay: 15,
		DefaultWalletID: &f.walletID,
	})
	require.NoError(t, err)
	f.cardID = *card.ID

	f.invoices = usecase.NewInvoice(f.reg.GetInvoiceRepository(), f.reg.GetCreditCardRepository(),
		f.reg.GetWalletRepository(), f.reg.GetMovementRepository(), f.reg.GetTransactionManager())
	f.movements = usecase.NewMovement(f.reg.GetMovementRepository(), f.reg.GetRecurrentMovementRepository(),
		f.reg.GetWalletRepository(), f.reg.GetSubCategoryRepository(), f.reg.GetInvoiceRepository(), &f.invoices,
		f.reg.GetCreditCardRepository(), f.reg.GetTransactionManager(), nil)
	f.transfers = usecase.NewTransfer(f.reg.GetMovementRepository(), f.reg.GetWalletRepository(),
		f.reg.GetTransactionManager(), nil)

	return f
}

func (f balanceFixture) purchase(amount money.Cents) domain.Movement {
	return domain.Movement{
		Description:    "purchase",
		Amount:         amount,
		Date:           &f.date,
		TypePayment:    domain.TypePaymentCreditCard,
		CategoryID:     &foodCategoryID,
		CreditCardInfo: &domain.CreditCardMovement{CreditCardID: &f.cardID},
	}
}

func (f balanceFixture) expense(amount money.Cents, paid bool) domain.Movement {
	return domain.Movement{
		Description: "expense",
		Amount:      amount,
		Date:        &f.date,
		WalletID:    &f.walletID,
		TypePayment: domain.TypePaymentDebit,
		CategoryID:  &foodCategoryID,
		IsPaid:      paid,
	}
}

func (f balanceFixture) scalar(t *testing.T, query string, args ...any) float64 {
	t.Helper()
	var value float64
	require.NoError(t, f.db.Raw(query, args...).Scan(&value).Error)
	return value
}

func (f balanceFixture) balance(t *testing.T, walletID uuid.UUID) float64 {
	return f.scalar(t, `SELECT balance FROM wallets WHERE id = ?`, walletID)
}

func (f balanceFixture) invoiceAmount(t *testing.T) float64 {
	return f.scalar(t, `SELECT amount FROM invoices WHERE credit_card_id = ?`, f.cardID)
}

func (f balanceFixture) cardLimit(t *testing.T) float64 {
	return f.scalar(t, `SELECT credit_limit FROM credit_cards WHERE id = ?`, f.cardID)
}

func parallel(n int, run func(i int) error) []error {
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = run(i)
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

func successes(errs []error) int {
	count := 0
	for _, err := range errs {
		if err == nil {
			count++
		}
	}
	return count
}

func TestIntegration_Balance_ParallelCardPurchases(t *testing.T) {
	// Arrange
	f := newBalanceFixture(t)
	first, err := f.movements.Add(f.ctx, f.purchase(-1000))
	require.NoError(t, err)

	// Act
	errs := parallel(parallelWrites, func(int) error {
		_, err := f.movements.Add(f.ctx, f.purchase(-1000))
		return err
	})

	// Assert
	assert.Equal(t, parallelWrites, successes(errs), errs)
	items := f.scalar(t, `SELECT SUM(amount) FROM movements WHERE invoice_id = ?`, first.CreditCardInfo.InvoiceID)
	assert.InDelta(t, -210, items, 0.001)
	assert.InDelta(t, items, f.invoiceAmount(t), 0.001)
	assert.InDelta(t, 100000-210, f.cardLimit(t), 0.001)
}

func TestIntegration_Balance_ParallelWalletMovements(t *testing.T) {
	// Arrange
	f := newBalanceFixture(t)

	// Act
	errs := parallel(parallelWrites, func(int) error {
		_, err := f.movements.Add(f.ctx, f.expense(-1000, true))
		return err
	})

	// Assert
	assert.Equal(t, parallelWrites, successes(errs), errs)
	assert.InDelta(t, 10000-200, f.balance(t, f.walletID), 0.001)
}

func TestIntegration_Balance_OppositeTransfersDoNotDeadlock(t *testing.T) {
	// Arrange
	f := newBalanceFixture(t)

	// Act
	errs := parallel(parallelWrites, func(i int) error {
		input := usecase.TransferInput{
			OriginWalletID: f.walletID, DestinationWalletID: f.otherID, Amount: 1000, Date: f.date, IsPaid: true,
		}
		if i%2 == 1 {
			input.OriginWalletID, input.DestinationWalletID, input.Amount = f.otherID, f.walletID, 400
		}
		_, err := f.transfers.Execute(f.ctx, input)
		return err
	})

	// Assert
	assert.Equal(t, parallelWrites, successes(errs), errs)
	assert.InDelta(t, 10000-100+40, f.balance(t, f.walletID), 0.001)
	assert.InDelta(t, 10000+100-40, f.balance(t, f.otherID), 0.001)
}

func TestIntegration_Balance_ParallelDeletesApplyOnce(t *testing.T) {
	// Arrange
	f := newBalanceFixture(t)
	paid, err := f.movements.Add(f.ctx, f.expense(-10000, true))
	require.NoError(t, err)
	purchase, err := f.movements.Add(f.ctx, f.purchase(-3000))
	require.NoError(t, err)
	_, err = f.movements.Add(f.ctx, f.purchase(-2000))
	require.NoError(t, err)

	// Act
	walletErrs := parallel(parallelWrites, func(int) error {
		return f.movements.DeleteOne(f.ctx, *paid.ID, f.date)
	})
	cardErrs := parallel(parallelWrites, func(int) error {
		return f.movements.DeleteOne(f.ctx, *purchase.ID, f.date)
	})

	// Assert
	assert.Equal(t, 1, successes(walletErrs))
	assert.Equal(t, 1, successes(cardErrs))
	assert.InDelta(t, 10000, f.balance(t, f.walletID), 0.001)
	assert.InDelta(t, -20, f.invoiceAmount(t), 0.001)
	assert.InDelta(t, 100000-20, f.cardLimit(t), 0.001)
}

func TestIntegration_Balance_ParallelPaymentsApplyOnce(t *testing.T) {
	// Arrange
	f := newBalanceFixture(t)
	purchase, err := f.movements.Add(f.ctx, f.purchase(-30000))
	require.NoError(t, err)
	pending, err := f.movements.Add(f.ctx, f.expense(-5000, false))
	require.NoError(t, err)

	// Act
	invoiceErrs := parallel(parallelWrites, func(int) error {
		_, err := f.invoices.Pay(f.ctx, *purchase.CreditCardInfo.InvoiceID, f.walletID, &f.date, nil)
		return err
	})
	movementErrs := parallel(parallelWrites, func(int) error {
		_, err := f.movements.Pay(f.ctx, *pending.ID, f.date)
		return err
	})

	// Assert
	assert.Equal(t, 1, successes(invoiceErrs))
	assert.Equal(t, 1, successes(movementErrs))
	assert.InDelta(t, 10000-350, f.balance(t, f.walletID), 0.001)
	assert.InDelta(t, 100000, f.cardLimit(t), 0.001)
}

func TestIntegration_Balance_ParallelEditsKeepInvoiceEqualToItems(t *testing.T) {
	// Arrange
	f := newBalanceFixture(t)
	purchase, err := f.movements.Add(f.ctx, f.purchase(-10000))
	require.NoError(t, err)

	// Act
	errs := parallel(parallelWrites, func(i int) error {
		if i%2 == 0 {
			_, err := f.movements.Add(f.ctx, f.purchase(-1000))
			return err
		}
		edit := f.purchase(money.Cents((-100 - i) * 100))
		edit.WalletID = &f.walletID
		_, err := f.movements.UpdateOne(f.ctx, *purchase.ID, edit)
		return err
	})

	// Assert
	assert.Equal(t, parallelWrites, successes(errs), errs)
	items := f.scalar(t, `SELECT SUM(amount) FROM movements WHERE invoice_id = ?`, purchase.CreditCardInfo.InvoiceID)
	assert.InDelta(t, items, f.invoiceAmount(t), 0.001)
	assert.InDelta(t, 100000+items, f.cardLimit(t), 0.001)
}

func TestIntegration_Balance_LegacyParallelDeletesApplyOnce(t *testing.T) {
	// Arrange
	f := newBalanceFixture(t)
	paid, err := f.movements.Add(f.ctx, f.expense(-10000, true))
	require.NoError(t, err)
	legacy := legacymovement.NewPgRepository(f.db, legacywallet.NewPgRepository(f.db), legacyrecurrent.NewRecurrentRepository(f.db))

	// Act
	errs := parallel(parallelWrites, func(int) error {
		return legacy.Delete(f.ctx, *paid.ID)
	})

	// Assert
	assert.Equal(t, 1, successes(errs))
	assert.InDelta(t, 10000, f.balance(t, f.walletID), 0.001)
}
