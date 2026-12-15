package database

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitializeDatabase_ReturnsErrorWhenMigrationsFail(t *testing.T) {
	t.Setenv("RUN_MIGRATIONS", "true")
	t.Setenv("ENVIRONMENT", "local")
	t.Setenv("POSTGRES_HOST", "127.0.0.1")
	t.Setenv("POSTGRES_PORT", "1")
	t.Setenv("POSTGRES_USER", "nobody")
	t.Setenv("POSTGRES_PASSWORD", "nobody")
	t.Setenv("POSTGRES_DATABASE", "unreachable")
	t.Setenv("PGCONNECT_TIMEOUT", "1")

	db, err := InitializeDatabase()

	require.Error(t, err)
	assert.Nil(t, db)
	assert.Contains(t, err.Error(), "could not run migrations")
}

func TestMigrationsEnabled(t *testing.T) {
	cases := map[string]bool{"": true, "true": true, "1": true, "false": false, "0": false, " FALSE ": false, "invalid": true}
	for value, want := range cases {
		t.Run(value, func(t *testing.T) {
			t.Setenv("RUN_MIGRATIONS", value)
			assert.Equal(t, want, MigrationsEnabled())
		})
	}
}
