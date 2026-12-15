package oauth

import (
	"net/http"
	"time"

	"personal-finance/internal/plataform/authentication"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type connectionRow struct {
	ID         uuid.UUID   `gorm:"column:id"`
	ClientName *string     `gorm:"column:client_name"`
	Scopes     StringArray `gorm:"column:scopes"`
	CreatedAt  time.Time   `gorm:"column:created_at"`
	LastUsedAt *time.Time  `gorm:"column:last_used_at"`
	RevokedAt  *time.Time  `gorm:"column:revoked_at"`
}

func (s *Server) listConnections(c *gin.Context) {
	ctx := c.Request.Context()
	var rows []connectionRow
	now := s.now()
	if err := s.db.WithContext(ctx).Raw(`
		SELECT c.id, cl.client_name, c.scopes, c.created_at, c.last_used_at, c.revoked_at
		FROM oauth_connections c JOIN oauth_clients cl ON cl.client_id = c.client_id
		WHERE c.user_id = ?
		  AND (
		    (c.revoked_at IS NULL AND EXISTS (SELECT 1 FROM oauth_tokens t WHERE t.connection_id = c.id))
		    OR (c.revoked_at IS NOT NULL AND c.revoked_at >= ?
		        AND EXISTS (SELECT 1 FROM mcp_writes w WHERE w.connection_id = c.id AND w.user_id = c.user_id AND w.status = 'committed'))
		  )
		ORDER BY (c.revoked_at IS NOT NULL),
		         CASE WHEN c.revoked_at IS NULL THEN c.last_used_at END DESC NULLS LAST,
		         CASE WHEN c.revoked_at IS NULL THEN c.created_at END DESC,
		         c.revoked_at DESC,
		         c.id`,
		authentication.UserIDFromContext(ctx), now.AddDate(0, -listRevokedWindowMonths, 0)).Scan(&rows).Error; err != nil {
		writeAPIError(c, http.StatusInternalServerError, "erro interno")
		return
	}
	out := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		var last any
		if r.LastUsedAt != nil {
			last = r.LastUsedAt.UTC().Format(time.RFC3339)
		}
		var revoked any
		if r.RevokedAt != nil {
			revoked = r.RevokedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, gin.H{
			"id":           r.ID,
			"client_name":  clientDisplayName(r.ClientName),
			"scopes":       []string(r.Scopes),
			"created_at":   r.CreatedAt.UTC().Format(time.RFC3339),
			"last_used_at": last,
			"revoked_at":   revoked,
		})
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) deleteConnection(c *gin.Context) {
	ctx := c.Request.Context()
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		writeAPIError(c, http.StatusNotFound, "conexão não encontrada")
		return
	}
	var owned int64
	if err := s.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM oauth_connections WHERE id = ? AND user_id = ?`,
		id, authentication.UserIDFromContext(ctx)).Scan(&owned).Error; err != nil {
		writeAPIError(c, http.StatusInternalServerError, "erro interno")
		return
	}
	if owned == 0 {
		writeAPIError(c, http.StatusNotFound, "conexão não encontrada")
		return
	}
	ok, err := s.revokeConnection(ctx, s.db, id, "USER")
	if err != nil {
		writeAPIError(c, http.StatusInternalServerError, "erro interno")
		return
	}
	if !ok {
		writeAPIError(c, http.StatusNotFound, "conexão não encontrada")
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) deleteAllConnections(c *gin.Context) {
	ctx := c.Request.Context()
	var ids []uuid.UUID
	if err := s.db.WithContext(ctx).Raw(`SELECT id FROM oauth_connections WHERE user_id = ? AND revoked_at IS NULL`,
		authentication.UserIDFromContext(ctx)).Scan(&ids).Error; err != nil {
		writeAPIError(c, http.StatusInternalServerError, "erro interno")
		return
	}
	for _, id := range ids {
		if _, err := s.revokeConnection(ctx, s.db, id, "USER"); err != nil {
			writeAPIError(c, http.StatusInternalServerError, "erro interno")
			return
		}
	}
	c.Status(http.StatusNoContent)
}

type betaRequest struct {
	Enabled *bool `json:"enabled"`
}

func (s *Server) setBeta(c *gin.Context) {
	var req betaRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Enabled == nil {
		writeAPIError(c, http.StatusBadRequest, "enabled é obrigatório")
		return
	}
	ctx := c.Request.Context()
	userID := c.Param("id")
	res := s.db.WithContext(ctx).Exec(`UPDATE users SET mcp_enabled = ? WHERE id = ?`, *req.Enabled, userID)
	if res.Error != nil {
		writeAPIError(c, http.StatusInternalServerError, "erro interno")
		return
	}
	if res.RowsAffected == 0 {
		writeAPIError(c, http.StatusNotFound, "usuário não encontrado")
		return
	}
	c.JSON(http.StatusOK, gin.H{"user_id": userID, "mcp_enabled": *req.Enabled})
}
