package database_test

import (
	"os"
	"testing"

	"personal-finance/internal/plataform/database"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type walletMoney struct {
	Balance             *float64
	BalanceCents        *int64
	InitialBalance      float64
	InitialBalanceCents int64
}

func TestSyncMoneyCents(t *testing.T) {
	dsn := os.Getenv("BALANCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BALANCE_TEST_DATABASE_URL não definida")
	}
	require.NoError(t, database.RunMigrations(dsn, "file://../../../db/migrations/"))
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)

	ptr := func(v float64) *float64 { return &v }
	cents := func(v int64) *int64 { return &v }

	tests := map[string]struct {
		insert   string
		updates  []string
		expected walletMoney
	}{
		"should fill cents when only the legacy columns are written": {
			insert:   "balance, initial_balance) VALUES (?, 'w', 'u', 3367.5800000000004, 33.333333)",
			expected: walletMoney{ptr(3367.58), cents(336758), 33.33, 3333},
		},
		"should fill legacy columns when only cents are written": {
			insert:   "balance_cents, initial_balance_cents) VALUES (?, 'w', 'u', -4590, 700)",
			expected: walletMoney{ptr(-45.9), cents(-4590), 7, 700},
		},
		"should round half cents away from zero": {
			insert:   "balance, initial_balance) VALUES (?, 'w', 'u', 1.005, -1.005)",
			expected: walletMoney{ptr(1.01), cents(101), -1.01, -101},
		},
		"should keep null balances null": {
			insert:   "balance) VALUES (?, 'w', 'u', NULL)",
			expected: walletMoney{nil, nil, 0, 0},
		},
		"should add deltas written by both api versions": {
			insert: "balance) VALUES (?, 'w', 'u', 0)",
			updates: []string{
				"balance = balance + 0.1", "balance_cents = balance_cents + 20",
				"balance = balance + 0.1", "description = 'x'",
			},
			expected: walletMoney{ptr(0.4), cents(40), 0, 0},
		},
		"should prefer cents when both change": {
			insert:   "balance) VALUES (?, 'w', 'u', 0)",
			updates:  []string{"balance = 1, balance_cents = 250"},
			expected: walletMoney{ptr(2.5), cents(250), 0, 0},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			tx := db.Begin()
			defer tx.Rollback()
			id := uuid.New()

			require.NoError(t, tx.Exec("INSERT INTO wallets (id, description, user_id, "+tc.insert, id).Error)
			for _, set := range tc.updates {
				require.NoError(t, tx.Exec("UPDATE wallets SET "+set+" WHERE id = ?", id).Error)
			}

			var got walletMoney
			require.NoError(t, tx.Table("wallets").Where("id = ?", id).Take(&got).Error)
			assert.Equal(t, tc.expected, got)
		})
	}
}
