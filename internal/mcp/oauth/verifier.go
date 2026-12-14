package oauth

import (
	"context"
	"errors"
	"slices"
	"time"

	"personal-finance/internal/plataform/authentication"

	"github.com/google/uuid"
)

// ErrInvalidToken: token inexistente, expirado, revogado, de outro resource, conexão revogada
// ou usuário fora do beta.
var ErrInvalidToken = errors.New("invalid token")

// Principal é quem chama o /mcp: a conexão e o usuário dono dela.
type Principal struct {
	ConnectionID uuid.UUID
	ClientName   string
	UserID       string
	Plan         authentication.Plan
	Scopes       []string
	ExpiresAt    time.Time
}

func (p *Principal) HasScope(scope string) bool { return slices.Contains(p.Scopes, scope) }

// VerifyAccessToken faz uma query só, sem cache (AYD-008 §1): token válido ⋈ conexão não
// revogada ⋈ flag de beta ⋈ plano vigente. Revogar vale na chamada seguinte.
func (s *Server) VerifyAccessToken(ctx context.Context, token string) (*Principal, error) {
	if token == "" {
		return nil, ErrInvalidToken
	}
	var row struct {
		ConnectionID uuid.UUID   `gorm:"column:connection_id"`
		TokenScopes  StringArray `gorm:"column:token_scopes"`
		ConnScopes   StringArray `gorm:"column:conn_scopes"`
		ExpiresAt    time.Time   `gorm:"column:expires_at"`
		UserID       string      `gorm:"column:user_id"`
		Resource     string      `gorm:"column:resource"`
		ClientName   *string     `gorm:"column:client_name"`
		Plus         bool        `gorm:"column:plus"`
	}
	now := s.now()
	res := s.db.WithContext(ctx).Raw(`
		SELECT t.connection_id, t.scopes AS token_scopes, c.scopes AS conn_scopes, t.expires_at,
		       c.user_id, c.resource, cl.client_name,
		       EXISTS (SELECT 1 FROM subscriptions s WHERE s.user_id = c.user_id AND s.status = 'active'
		               AND (s.current_period_end IS NULL OR s.current_period_end > ?)) AS plus
		FROM oauth_tokens t
		JOIN oauth_connections c ON c.id = t.connection_id
		JOIN oauth_clients cl ON cl.client_id = c.client_id
		JOIN users u ON u.id = c.user_id
		WHERE t.token_hash = ? AND t.kind = 'ACCESS'
		  AND t.revoked_at IS NULL AND t.expires_at > ? AND c.revoked_at IS NULL
		  AND u.mcp_enabled`,
		now, hashToken(token), now).Scan(&row)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 || row.Resource != s.cfg.Resource() {
		return nil, ErrInvalidToken
	}
	_ = s.db.WithContext(ctx).Exec(`UPDATE oauth_connections SET last_used_at = ?
		WHERE id = ? AND (last_used_at IS NULL OR last_used_at < ?)`,
		now, row.ConnectionID, now.Add(-lastUsedResolution)).Error

	scopes := []string(row.ConnScopes)
	if row.TokenScopes != nil {
		scopes = row.TokenScopes
	}
	name := ""
	if row.ClientName != nil {
		name = *row.ClientName
	}
	plan := authentication.PlanFree
	if row.Plus {
		plan = authentication.PlanPlus
	}
	return &Principal{
		ConnectionID: row.ConnectionID, ClientName: name, UserID: row.UserID,
		Plan: plan, Scopes: scopes, ExpiresAt: row.ExpiresAt,
	}, nil
}
