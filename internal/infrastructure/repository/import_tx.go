package repository

import (
	"context"
	"database/sql"

	"github.com/jackc/pgx/v5"
	"gorm.io/gorm"
)

type execModeTx struct {
	gorm.Tx
}

func (t execModeTx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return t.Tx.ExecContext(ctx, query, withExecMode(args)...)
}

func (t execModeTx) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return t.Tx.QueryContext(ctx, query, withExecMode(args)...)
}

func (t execModeTx) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return t.Tx.QueryRowContext(ctx, query, withExecMode(args)...)
}

func withExecMode(args []any) []any {
	return append([]any{pgx.QueryExecModeExec}, args...)
}

func unprepared(ctx context.Context, tx *gorm.DB) *gorm.DB {
	pool := tx.Statement.ConnPool
	if prepared, ok := pool.(*gorm.PreparedStmtTX); ok {
		pool = prepared.Tx
	}

	inner, ok := pool.(gorm.Tx)
	if !ok || tx.Dialector.Name() != "postgres" {
		return tx.WithContext(ctx)
	}

	session := tx.Session(&gorm.Session{NewDB: true, Context: ctx})
	session.Statement.ConnPool = execModeTx{inner}
	return session
}
