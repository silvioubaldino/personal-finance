package usecase_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"personal-finance/internal/bootstrap/registry"
	statementboot "personal-finance/internal/bootstrap/statement"
	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/api"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/internal/plataform/database"
	"personal-finance/internal/usecase"
	"personal-finance/pkg/log"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const maxConfirmStatements = 20

type queryRecorder struct {
	mu         sync.Mutex
	queries    []string
	prepares   int
	roundTrips int
}

type recorded struct {
	queries    []string
	prepares   int
	roundTrips int
}

func (r *queryRecorder) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.queries = append(r.queries, strings.Join(strings.Fields(data.SQL), " "))
	return ctx
}

func (r *queryRecorder) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (r *queryRecorder) TracePrepareStart(ctx context.Context, _ *pgx.Conn, _ pgx.TracePrepareStartData) context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.prepares++
	return ctx
}

func (r *queryRecorder) TracePrepareEnd(context.Context, *pgx.Conn, pgx.TracePrepareEndData) {}

func (r *queryRecorder) Write(trace []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.roundTrips += bytes.Count(trace, []byte("ReadyForQuery"))
	return len(trace), nil
}

func (r *queryRecorder) reset() recorded {
	r.mu.Lock()
	defer r.mu.Unlock()
	seen := recorded{queries: r.queries, prepares: r.prepares, roundTrips: r.roundTrips}
	r.queries, r.prepares, r.roundTrips = nil, 0, 0
	return seen
}

func openTracedDB(t *testing.T, dsn string, maxConns int) (*gorm.DB, *queryRecorder) {
	t.Helper()
	config, err := pgx.ParseConfig(dsn)
	require.NoError(t, err)
	recorder := &queryRecorder{}
	config.Tracer = recorder
	sqlDB := stdlib.OpenDB(*config, stdlib.OptionAfterConnect(func(_ context.Context, conn *pgx.Conn) error {
		conn.PgConn().Frontend().Trace(recorder, pgproto3.TracerOptions{SuppressTimestamps: true})
		return nil
	}))
	sqlDB.SetMaxOpenConns(maxConns)
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent), PrepareStmt: true, TranslateError: true,
	})
	require.NoError(t, err)
	return db, recorder
}

type confirmFixture struct {
	ctx      context.Context
	userID   string
	db       *gorm.DB
	dsn      string
	walletID uuid.UUID
	cardID   uuid.UUID
}

func newConfirmFixture(t *testing.T, plan authentication.Plan, maxConns int) confirmFixture {
	t.Helper()
	dsn := os.Getenv("BALANCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BALANCE_TEST_DATABASE_URL não definida")
	}
	t.Setenv("PLAN_FREE_MOVEMENTS_PER_MONTH_LIMIT", "100000")
	log.SetGlobalLogger(log.New(log.WithLevel("error")))
	require.NoError(t, database.RunMigrations(dsn, "file://../../db/migrations/"))

	db, _ := openTracedDB(t, dsn, maxConns)

	userID := "uid-confirm-" + uuid.NewString()
	ctx := context.WithValue(context.Background(), authentication.UserID, userID) //nolint:staticcheck
	ctx = authentication.ContextWithAuth(ctx, authentication.NewAuthContext(userID, "", plan, "", "", "", true))
	f := confirmFixture{ctx: ctx, userID: userID, db: db, dsn: dsn, walletID: uuid.New()}

	require.NoError(t, db.Exec(`INSERT INTO users(id) VALUES (?)`, userID).Error)
	require.NoError(t, db.Exec(`INSERT INTO wallets(id, description, balance, user_id) VALUES (?, 'A', 10000, ?)`,
		f.walletID, userID).Error)
	card, err := registry.NewRegistry(db).GetCreditCardRepository().Add(f.ctx, nil, domain.CreditCard{
		Name: "Card", CreditLimit: 100000000, ClosingDay: 5, DueDay: 15, DefaultWalletID: &f.walletID,
	})
	require.NoError(t, err)
	f.cardID = *card.ID

	return f
}

func (f confirmFixture) useCase(options ...usecase.StatementOption) *usecase.StatementUseCase {
	return f.useCaseOn(f.db, options...)
}

func (f confirmFixture) useCaseOn(db *gorm.DB, options ...usecase.StatementOption) *usecase.StatementUseCase {
	reg := registry.NewRegistry(db)
	invoices := statementboot.PaymentInvoices(db)
	return usecase.NewStatementUseCase(nil, nil, reg.GetMovementRepository(), reg.GetCategoryRepository(),
		reg.GetPlanLimitsValidator(), nil, invoices, reg.GetInvoiceRepository(), reg.GetCreditCardRepository(),
		reg.GetTransactionManager(), reg.GetImportRepository(), statementboot.PaymentInvoices, options...)
}

func (f confirmFixture) count(t *testing.T, query string, args ...any) float64 {
	t.Helper()
	var value float64
	require.NoError(t, f.db.Raw(query, args...).Scan(&value).Error)
	return value
}

func (f confirmFixture) invoiceInput(prefix string, lines int) domain.InvoiceConfirmInput {
	input := domain.InvoiceConfirmInput{CreditCardID: f.cardID}
	for i := range lines {
		m := domain.ExtractedMovement{Date: "2026-03-10", Description: fmt.Sprintf("%s %03d", prefix, i), Amount: -1000}
		if i%5 == 0 {
			number, total := 1, 12
			m.InstallmentNumber, m.TotalInstallments = &number, &total
		}
		input.Movements = append(input.Movements, m)
	}
	return input
}

func (f confirmFixture) linkItems(t *testing.T, count int) []domain.ExtractedMovement {
	t.Helper()
	var groups []uuid.UUID
	require.NoError(t, f.db.Raw(`SELECT installment_group_id FROM movements WHERE user_id = ? AND installment_number = 1
		ORDER BY description LIMIT ?`, f.userID, count).Scan(&groups).Error)
	require.Len(t, groups, count)

	items := make([]domain.ExtractedMovement, count)
	for i := range groups {
		number, total := 1, 12
		items[i] = domain.ExtractedMovement{
			Date: "2026-03-10", Description: fmt.Sprintf("LINK %03d", i), Amount: -1100,
			InstallmentNumber: &number, TotalInstallments: &total, InstallmentGroupID: &groups[i],
		}
	}
	return items
}

func (f confirmFixture) statementInput(t *testing.T, prefix string, lines int) domain.StatementConfirmInput {
	t.Helper()
	input := domain.StatementConfirmInput{WalletID: f.walletID}
	today := time.Now().UTC().Format(time.DateOnly)
	for i := range lines {
		m := domain.ExtractedMovement{Date: today, Description: fmt.Sprintf("%s %03d", prefix, i), Amount: -1000}
		if i%5 == 0 {
			recurrenceID := uuid.New()
			require.NoError(t, f.db.Exec(`INSERT INTO recurrent_movements(id, description, amount, initial_date, category_id, wallet_id, user_id)
				VALUES (?, 'r', -10, ?, ?, ?, ?)`, recurrenceID, today, foodCategoryID, f.walletID, f.userID).Error)
			m.RecurrenceID = &recurrenceID
			if i%10 == 0 {
				require.NoError(t, f.db.Exec(`INSERT INTO movements(id, description, amount, date, user_id, is_paid, recurrent_id, wallet_id, type_payment, category_id, date_create, date_update)
					VALUES (?, 'occurrence', -9, ?, ?, true, ?, ?, 'debit', ?, now(), now())`,
					uuid.New(), today, f.userID, recurrenceID, f.walletID, foodCategoryID).Error)
			}
		}
		input.Movements = append(input.Movements, m)
	}
	return input
}

func TestConfirmStatementCount(t *testing.T) {
	f := newConfirmFixture(t, authentication.PlanFree, 4)

	measure := func(t *testing.T, name string, confirm func(uc *usecase.StatementUseCase) (domain.StatementConfirmResult, error)) int {
		t.Helper()
		db, recorder := openTracedDB(t, f.dsn, 2)
		uc := f.useCaseOn(db)
		recorder.reset()
		result, err := confirm(uc)
		require.NoError(t, err)
		require.Empty(t, result.Errors)
		seen := recorder.reset()
		t.Logf("%s: %d queries, %d prepares, %d round trips, created=%d skipped=%d",
			name, len(seen.queries), seen.prepares, seen.roundTrips, result.Created, result.Skipped)
		for _, query := range seen.queries {
			t.Logf("  %.130s", query)
		}
		assert.Zero(t, seen.prepares)
		assert.LessOrEqual(t, seen.roundTrips, len(seen.queries)+1)
		assert.LessOrEqual(t, seen.roundTrips, maxConfirmStatements)
		return seen.roundTrips
	}

	invoice := func(input domain.InvoiceConfirmInput, links int) func(*usecase.StatementUseCase) (domain.StatementConfirmResult, error) {
		if links > 0 {
			lines := len(input.Movements)
			input.Movements = append(input.Movements[:lines-links], f.linkItems(t, links)...)
		}
		return func(uc *usecase.StatementUseCase) (domain.StatementConfirmResult, error) {
			return uc.ConfirmInvoice(f.ctx, input)
		}
	}
	statement := func(prefix string, lines int) func(*usecase.StatementUseCase) (domain.StatementConfirmResult, error) {
		input := f.statementInput(t, prefix, lines)
		return func(uc *usecase.StatementUseCase) (domain.StatementConfirmResult, error) {
			return uc.Confirm(f.ctx, input)
		}
	}

	measure(t, "invoice 60 creating the invoices", invoice(f.invoiceInput("SEED", 60), 0))

	small := measure(t, "invoice 10", invoice(f.invoiceInput("A", 10), 2))
	large := measure(t, "invoice 100", invoice(f.invoiceInput("B", 100), 10))
	assert.Equal(t, small, large)

	worst := func(prefix string, lines, links, total int) domain.InvoiceConfirmInput {
		input := f.invoiceInput(prefix, lines)
		for i := range input.Movements {
			if i%5 == 0 {
				installments := total
				input.Movements[i].TotalInstallments = &installments
			}
		}
		return input
	}
	before := f.count(t, `SELECT COUNT(*) FROM invoices WHERE user_id = ?`, f.userID)
	measure(t, "invoice 10 with new invoices, series and links", invoice(worst("E", 10, 2, 24), 2))
	middle := f.count(t, `SELECT COUNT(*) FROM invoices WHERE user_id = ?`, f.userID)
	measure(t, "invoice 100 with new invoices, series and links", invoice(worst("F", 100, 10, 36), 10))
	assert.Greater(t, middle, before)
	assert.Greater(t, f.count(t, `SELECT COUNT(*) FROM invoices WHERE user_id = ?`, f.userID), middle)

	small = measure(t, "statement 10", statement("C", 10))
	large = measure(t, "statement 100", statement("D", 100))
	assert.Equal(t, small, large)

	total := f.count(t, `SELECT COALESCE(SUM(amount), 0) FROM invoices WHERE user_id = ?`, f.userID)
	assert.InDelta(t, f.count(t, `SELECT COALESCE(SUM(amount), 0) FROM movements WHERE user_id = ? AND invoice_id IS NOT NULL`, f.userID), total, 0.001)
	assert.InDelta(t, 1000000+total, f.count(t, `SELECT credit_limit FROM credit_cards WHERE id = ?`, f.cardID), 0.001)
}

func TestConfirmWithTinyPoolDoesNotDeadlock(t *testing.T) {
	const requests = 8
	f := newConfirmFixture(t, authentication.PlanFree, 2)
	uc := f.useCase()
	ctx, cancel := context.WithTimeout(f.ctx, 30*time.Second)
	defer cancel()

	t.Run("invoice", func(t *testing.T) {
		input := f.invoiceInput("POOL", 30)
		results := make([]domain.StatementConfirmResult, requests)
		errs := parallel(requests, func(i int) error {
			var err error
			results[i], err = uc.ConfirmInvoice(ctx, input)
			return err
		})

		created, already := 0, 0
		for i, err := range errs {
			require.NoError(t, err)
			created += results[i].Created
			already += results[i].AlreadyImported
		}
		assert.Equal(t, 30+6*11, created)
		assert.Equal(t, (requests-1)*(30+6*11), already)
	})

	t.Run("statement with invoice payment", func(t *testing.T) {
		var ids []uuid.UUID
		require.NoError(t, f.db.Raw(`SELECT id FROM invoices WHERE user_id = ? ORDER BY period_start LIMIT 1`, f.userID).Scan(&ids).Error)
		require.Len(t, ids, 1)
		invoiceID := ids[0]
		input := f.statementInput(t, "POOL", 10)
		input.Movements = append(input.Movements, domain.ExtractedMovement{
			Date: "2026-03-01", Description: "PAGAMENTO FATURA", Amount: -2000,
			InvoicePayment: &domain.InvoicePaymentLink{InvoiceID: invoiceID, Kind: domain.InvoicePaymentKindAdvance},
		})
		results := make([]domain.StatementConfirmResult, requests)
		errs := parallel(requests, func(i int) error {
			var err error
			results[i], err = uc.Confirm(ctx, input)
			return err
		})

		created, payments := 0, 0
		for i, err := range errs {
			require.NoError(t, err)
			require.Empty(t, results[i].Errors)
			created += results[i].Created
			payments += results[i].InvoicePaymentsCreated
		}
		assert.Equal(t, 10, created)
		assert.Equal(t, 1, payments)
	})
}

func TestConfirmImportInProgress(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newConfirmFixture(t, authentication.PlanPlus, 4)
	uc := f.useCase(usecase.WithImportLockWait(300 * time.Millisecond))

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(f.ctx)
		c.Set(authentication.UserID, f.userID)
		c.Next()
	})
	api.NewStatementHandlers(router, uc)

	tests := map[string]struct {
		kind    domain.ImportKind
		account uuid.UUID
		path    string
		body    string
	}{
		"invoice": {
			kind: domain.ImportKindInvoice, account: f.cardID, path: "/v2/statements/confirm-invoice",
			body: fmt.Sprintf(`{"credit_card_id":%q,"movements":[{"date":"2026-03-10","description":"HELD","amount":-10}]}`, f.cardID),
		},
		"statement": {
			kind: domain.ImportKindStatement, account: f.walletID, path: "/v2/statements/confirm",
			body: fmt.Sprintf(`{"wallet_id":%q,"movements":[{"date":"2026-03-10","description":"HELD","amount":-10}]}`, f.walletID),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			holder := f.db.Begin()
			require.NoError(t, holder.Error)
			defer holder.Rollback()
			require.NoError(t, registry.NewRegistry(f.db).GetImportRepository().
				LockAccount(f.ctx, holder, tc.kind, tc.account, time.Second))

			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body)))

			assert.Equal(t, http.StatusConflict, response.Code)
			assert.Contains(t, response.Body.String(), `"import_in_progress"`)
			assert.Zero(t, f.count(t, `SELECT COUNT(*) FROM movements WHERE user_id = ?`, f.userID))
			assert.Zero(t, f.count(t, `SELECT COUNT(*) FROM invoices WHERE user_id = ?`, f.userID))
		})
	}
}
