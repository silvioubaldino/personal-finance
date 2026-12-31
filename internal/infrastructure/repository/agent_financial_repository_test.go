package repository_test

import (
	"context"
	"os"
	"testing"

	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/repository"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/internal/plataform/database"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestAgentFinancialRepository_GetBudgetStatus(t *testing.T) {
	dsn := os.Getenv("MCP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("MCP_TEST_DATABASE_URL não definida")
	}
	require.NoError(t, database.RunMigrations(dsn, "file://../../../db/migrations/"))
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	type (
		estimate struct {
			category string
			month    int
			cents    int64
		}
		movement struct {
			category    string
			date        string
			cents       int64
			isPaid      bool
			typePayment domain.TypePayment
		}
		input struct {
			month     int
			year      int
			estimates []estimate
			movements []movement
		}
		expected struct {
			output domain.AgentBudgetStatus
			err    error
		}
	)

	tests := map[string]struct {
		input    input
		expected expected
	}{
		"should return estimated and actual by category when there are paid movements in the month": {
			input: input{
				month: 3, year: 2026,
				estimates: []estimate{{"Food", 3, -100000}, {"Leisure", 3, -20000}, {"Food", 4, -50000}},
				movements: []movement{
					{"Food", "2026-03-01", -30050, true, domain.TypePaymentDebit},
					{"Food", "2026-03-31", -20000, true, domain.TypePaymentDebit},
					{"Food", "2026-03-10", -999, false, domain.TypePaymentDebit},
					{"Food", "2026-04-01", -888, true, domain.TypePaymentDebit},
					{"Food", "2026-03-10", -777, true, domain.TypePaymentInternalTransfer},
				},
			},
			expected: expected{
				output: domain.AgentBudgetStatus{
					Period: "2026-03",
					Categories: []domain.AgentBudgetItem{
						{Name: "Food", Estimated: -1000, Actual: -500.5, Variance: 499.5, VariancePct: 50},
						{Name: "Leisure", Estimated: -200, Actual: 0, Variance: 200, VariancePct: 100},
					},
				},
			},
		},
		"should return no categories when the month has no estimate": {
			input: input{
				month: 5, year: 2026,
				estimates: []estimate{{"Food", 3, -100000}},
			},
			expected: expected{
				output: domain.AgentBudgetStatus{Period: "2026-05", Categories: []domain.AgentBudgetItem{}},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				userID     = "uid-budget-" + uuid.NewString()
				walletID   = uuid.New()
				categories = map[string]uuid.UUID{"Food": uuid.New(), "Leisure": uuid.New()}
				ctx        = context.WithValue(context.Background(), authentication.UserID, userID)
				tx         = db.Begin()
				repo       = repository.NewAgentFinancialRepository(tx)
			)
			defer tx.Rollback()
			require.NoError(t, tx.Exec(`INSERT INTO users(id) VALUES (?)`, userID).Error)
			require.NoError(t, tx.Exec(`INSERT INTO wallets(id, description, balance, user_id) VALUES (?, 'Checking', 0, ?)`, walletID, userID).Error)
			for description, id := range categories {
				require.NoError(t, tx.Exec(`INSERT INTO categories(id, description, user_id) VALUES (?, ?, ?)`, id, description, userID).Error)
			}
			for _, e := range tc.input.estimates {
				require.NoError(t, tx.Exec(`INSERT INTO estimate_categories(id, category_id, month, year, amount_cents, user_id) VALUES (?, ?, ?, ?, ?, ?)`,
					uuid.New(), categories[e.category], e.month, tc.input.year, e.cents, userID).Error)
			}
			for _, m := range tc.input.movements {
				require.NoError(t, tx.Exec(`INSERT INTO movements(id, description, amount_cents, date, user_id, is_paid, category_id, wallet_id, type_payment) VALUES (?, 'm', ?, ?, ?, ?, ?, ?, ?)`,
					uuid.New(), m.cents, m.date, userID, m.isPaid, categories[m.category], walletID, string(m.typePayment)).Error)
			}

			// Act
			output, err := repo.GetBudgetStatus(ctx, tc.input.month, tc.input.year)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.output, output)
		})
	}
}
