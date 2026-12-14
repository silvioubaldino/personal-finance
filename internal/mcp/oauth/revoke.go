package oauth

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (s *Server) revokeConnection(ctx context.Context, db *gorm.DB, id uuid.UUID, reason string) (bool, error) {
	db = db.WithContext(ctx)
	now := s.now()
	res := db.Exec(`UPDATE oauth_connections SET revoked_at = ?, revoked_reason = ?
		WHERE id = ? AND revoked_at IS NULL`, now, reason, id)
	if res.Error != nil {
		return false, res.Error
	}
	if res.RowsAffected == 0 {
		return false, nil
	}
	if err := db.Exec(`UPDATE oauth_tokens SET revoked_at = ? WHERE connection_id = ? AND revoked_at IS NULL`, now, id).Error; err != nil {
		return true, err
	}
	return true, nil
}

// revoke (RFC 7009): responde sempre 200; o client_id precisa ser o dono do token.
func (s *Server) revoke(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxFormBytes)
	if err := c.Request.ParseForm(); err == nil {
		f := c.Request.PostForm
		s.doRevoke(c.Request.Context(), f.Get("token"), f.Get("client_id"))
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{})
}

func (s *Server) doRevoke(ctx context.Context, token, clientID string) {
	if token == "" || clientID == "" {
		return
	}
	var row struct {
		ID           uuid.UUID `gorm:"column:id"`
		Kind         string    `gorm:"column:kind"`
		ConnectionID uuid.UUID `gorm:"column:connection_id"`
		ClientID     string    `gorm:"column:client_id"`
	}
	res := s.db.WithContext(ctx).Raw(`
		SELECT t.id, t.kind, t.connection_id, c.client_id
		FROM oauth_tokens t JOIN oauth_connections c ON c.id = t.connection_id
		WHERE t.token_hash = ?`, hashToken(token)).Scan(&row)
	if res.Error != nil || res.RowsAffected == 0 || row.ClientID != clientID {
		return
	}
	if row.Kind == "REFRESH" {
		_, _ = s.revokeConnection(ctx, s.db, row.ConnectionID, "CLIENT_REVOKE")
		return
	}
	_ = s.db.WithContext(ctx).Exec(`UPDATE oauth_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, s.now(), row.ID).Error
}
