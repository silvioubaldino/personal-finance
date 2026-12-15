package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	writeTTL        = 10 * time.Minute
	preparesPerMin  = 30
	dailyWriteLimit = 100

	statusPending   = "pending"
	statusCommitted = "committed"
	statusExpired   = "expired"
)

type writeRow struct {
	ID           uuid.UUID  `gorm:"column:id"`
	UserID       string     `gorm:"column:user_id"`
	ConnectionID uuid.UUID  `gorm:"column:connection_id"`
	Tool         string     `gorm:"column:tool"`
	Args         string     `gorm:"column:args"`
	Summary      string     `gorm:"column:summary"`
	Changes      string     `gorm:"column:changes"`
	Effects      string     `gorm:"column:effects"`
	Warnings     string     `gorm:"column:warnings"`
	Before       *string    `gorm:"column:before"`
	After        *string    `gorm:"column:after"`
	EntityIDs    string     `gorm:"column:entity_ids"`
	AppURL       string     `gorm:"column:app_url"`
	Status       string     `gorm:"column:status"`
	ExpiresAt    time.Time  `gorm:"column:expires_at"`
	CommittedAt  *time.Time `gorm:"column:committed_at"`
}

const writeColumns = `id, user_id, connection_id, tool, args::text AS args, summary, changes::text AS changes,
	effects::text AS effects, warnings::text AS warnings, before::text AS before, after::text AS after,
	entity_ids::text AS entity_ids, app_url, status, expires_at, committed_at`

func jsonText(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

func insertPendingWrite(ctx context.Context, db *gorm.DB, row writeRow) error {
	return db.WithContext(ctx).Exec(`
		INSERT INTO mcp_writes (id, user_id, connection_id, tool, args, summary, changes, effects, warnings, before,
		                        entity_ids, app_url, status, expires_at)
		VALUES (?, ?, ?, ?, ?::jsonb, ?, ?::jsonb, ?::jsonb, ?::jsonb, ?::jsonb, ?::uuid[], ?, 'pending', ?)`,
		row.ID, row.UserID, row.ConnectionID, row.Tool, row.Args, row.Summary, row.Changes, row.Effects, row.Warnings,
		row.Before, row.EntityIDs, row.AppURL, row.ExpiresAt).Error
}

func lockWrite(ctx context.Context, tx *gorm.DB, id, connectionID uuid.UUID) (*writeRow, error) {
	var rows []writeRow
	err := tx.WithContext(ctx).Raw(`SELECT `+writeColumns+` FROM mcp_writes WHERE id = ? AND connection_id = ? FOR UPDATE`,
		id, connectionID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func markWriteCommitted(ctx context.Context, tx *gorm.DB, row *writeRow, after any, ids []uuid.UUID, appURL string, now time.Time) (bool, error) {
	afterJSON, err := jsonText(after)
	if err != nil {
		return false, err
	}
	res := tx.WithContext(ctx).Exec(`
		UPDATE mcp_writes SET status = 'committed', after = ?::jsonb, entity_ids = ?::uuid[], app_url = ?, committed_at = ?
		WHERE id = ? AND status = 'pending' AND connection_id = ? AND expires_at > ?`,
		afterJSON, formatUUIDArray(ids), appURL, now, row.ID, row.ConnectionID, now)
	return res.RowsAffected == 1, res.Error
}

func markWriteExpired(ctx context.Context, tx *gorm.DB, id uuid.UUID) error {
	return tx.WithContext(ctx).Exec(`UPDATE mcp_writes SET status = ? WHERE id = ? AND status = ?`,
		statusExpired, id, statusPending).Error
}

func lockUserQuota(ctx context.Context, tx *gorm.DB, userID string) error {
	return tx.WithContext(ctx).Exec(`SELECT pg_advisory_xact_lock(hashtextextended('mcp_writes_quota:' || ?, 0))`, userID).Error
}

func countCommittedToday(ctx context.Context, db *gorm.DB, userID string, now time.Time) (int64, error) {
	local := now.In(saoPaulo)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, saoPaulo)
	var n int64
	err := db.WithContext(ctx).Raw(`
		SELECT COUNT(*) FROM mcp_writes
		WHERE user_id = ? AND status = 'committed' AND committed_at >= ? AND committed_at < ?`,
		userID, start, start.AddDate(0, 0, 1)).Scan(&n).Error
	return n, err
}

func formatUUIDArray(ids []uuid.UUID) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = id.String()
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func parseUUIDArray(s string) []uuid.UUID {
	s = strings.Trim(s, "{}")
	out := []uuid.UUID{}
	if s == "" {
		return out
	}
	for _, part := range strings.Split(s, ",") {
		if id, err := uuid.Parse(strings.TrimSpace(part)); err == nil {
			out = append(out, id)
		}
	}
	return out
}
