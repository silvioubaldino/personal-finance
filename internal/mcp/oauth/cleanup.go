package oauth

import (
	"context"
	"time"

	"personal-finance/pkg/log"
)

const cleanupEvery = time.Hour

func (s *Server) MaybeCleanup(ctx context.Context) {
	now := s.now()
	last := s.lastCleanup.Load()
	if now.Unix()-last < int64(cleanupEvery/time.Second) || !s.lastCleanup.CompareAndSwap(last, now.Unix()) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		s.Cleanup(ctx)
	}()
}

func (s *Server) Cleanup(ctx context.Context) {
	now := s.now()
	yearAgo := now.AddDate(-1, 0, 0)
	db := s.db.WithContext(ctx)
	stmts := []struct {
		sql  string
		args []any
	}{
		{`DELETE FROM oauth_authorization_requests WHERE expires_at < ?`, []any{now.Add(-24 * time.Hour)}},
		{`DELETE FROM oauth_tokens WHERE expires_at < ?`, []any{now.Add(-7 * 24 * time.Hour)}},
		{`DELETE FROM oauth_connections c WHERE c.created_at < ? AND c.revoked_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM oauth_tokens t WHERE t.connection_id = c.id)`, []any{now.Add(-time.Hour)}},
		{`DELETE FROM mcp_writes WHERE status IN ('pending', 'expired') AND expires_at < ?`, []any{now.Add(-time.Hour)}},
		{`DELETE FROM mcp_writes WHERE created_at < ?`, []any{yearAgo}},
		{`DELETE FROM oauth_connections c WHERE c.revoked_at < ?
			AND NOT EXISTS (SELECT 1 FROM mcp_writes w WHERE w.connection_id = c.id AND w.created_at >= ?)`, []any{yearAgo, yearAgo}},
	}
	for _, st := range stmts {
		if err := db.Exec(st.sql, st.args...).Error; err != nil {
			log.ErrorContext(ctx, "mcp oauth cleanup", log.Err(err))
		}
	}
	if err := s.deleteOrphanClients(ctx); err != nil {
		log.ErrorContext(ctx, "mcp oauth cleanup", log.Err(err))
	}
}

const orphanClientCond = `NOT EXISTS (SELECT 1 FROM oauth_connections o WHERE o.client_id = c.client_id)`

func (s *Server) deleteOrphanClients(ctx context.Context) error {
	return s.db.WithContext(ctx).Exec(`DELETE FROM oauth_clients c WHERE c.created_at < ? AND `+orphanClientCond,
		s.now().Add(-orphanClientTTL)).Error
}

func (s *Server) countOrphanClients(ctx context.Context) (int64, error) {
	var n int64
	err := s.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM oauth_clients c WHERE ` + orphanClientCond).Scan(&n).Error
	return n, err
}

func (s *Server) orphanClientsOfIP(ctx context.Context, ip string) (int64, *time.Time, error) {
	var row struct {
		N      int64      `gorm:"column:n"`
		Oldest *time.Time `gorm:"column:oldest"`
	}
	err := s.db.WithContext(ctx).Raw(`SELECT COUNT(*) AS n, MIN(c.created_at) AS oldest FROM oauth_clients c
		WHERE c.registered_ip = ? AND c.created_at >= ? AND `+orphanClientCond,
		ip, s.now().Add(-orphanClientTTL)).Scan(&row).Error
	return row.N, row.Oldest, err
}
