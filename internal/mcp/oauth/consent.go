package oauth

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"time"

	"personal-finance/internal/mcp/safetext"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/pkg/log"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type authRequestRow struct {
	ID          uuid.UUID   `gorm:"column:id"`
	ClientID    string      `gorm:"column:client_id"`
	ClientName  *string     `gorm:"column:client_name"`
	RedirectURI string      `gorm:"column:redirect_uri"`
	State       string      `gorm:"column:state"`
	Scopes      StringArray `gorm:"column:scopes"`
	Resource    string      `gorm:"column:resource"`
	Status      string      `gorm:"column:status"`
	ExpiresAt   time.Time   `gorm:"column:expires_at"`
}

const authRequestSelect = `
	SELECT ar.id, ar.client_id, c.client_name, ar.redirect_uri, ar.state, ar.scopes, ar.resource, ar.status, ar.expires_at
	FROM oauth_authorization_requests ar JOIN oauth_clients c ON c.client_id = ar.client_id`

const (
	msgRequestGone = "pedido de conexão expirado; refaça pela sua IA"
	msgNotInBeta   = "conectar uma IA ainda não está disponível para sua conta"
	msgReauth      = "reauth_required"

	notifyTimeout = 5 * time.Second

	maxClientNameRunes = 100
)

func (s *Server) recentLogin(ctx context.Context) bool {
	a, ok := authentication.AuthFromContext(ctx)
	if !ok || a.AuthTime.IsZero() {
		return false
	}
	return s.now().Sub(a.AuthTime) <= recentLoginWindow
}

func (s *Server) notifyConnection(ctx context.Context, userID, clientName string, connectionID uuid.UUID) {
	if s.notifier == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), notifyTimeout)
	defer cancel()
	if err := s.notifier.ConnectionCreated(ctx, userID, safetext.Clean(clientName, maxClientNameRunes), connectionID); err != nil {
		log.ErrorContext(ctx, "mcp connection push", log.Err(err))
	}
}

func clientDisplayName(n *string) string {
	if n == nil {
		return "Aplicativo sem nome"
	}
	name := safetext.Clean(*n, maxClientNameRunes)
	if name == "" {
		return "Aplicativo sem nome"
	}
	return name
}

func (s *Server) betaEnabled(ctx context.Context, db *gorm.DB, userID string) (bool, error) {
	var enabled bool
	err := db.WithContext(ctx).Raw(`SELECT COALESCE((SELECT mcp_enabled FROM users WHERE id = ?), false)`, userID).Scan(&enabled).Error
	return enabled, err
}

func (s *Server) getAuthorizationRequest(c *gin.Context) {
	ctx := c.Request.Context()
	ok, err := s.betaEnabled(ctx, s.db, authentication.UserIDFromContext(ctx))
	if err != nil {
		writeAPIError(c, http.StatusInternalServerError, "erro interno")
		return
	}
	if !ok {
		writeAPIError(c, http.StatusForbidden, msgNotInBeta)
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		writeAPIError(c, http.StatusNotFound, msgRequestGone)
		return
	}
	var row authRequestRow
	res := s.db.WithContext(ctx).Raw(authRequestSelect+` WHERE ar.id = ?`, id).Scan(&row)
	if res.Error != nil {
		writeAPIError(c, http.StatusInternalServerError, "erro interno")
		return
	}
	if res.RowsAffected == 0 || row.Status != "PENDING" || !s.now().Before(row.ExpiresAt) {
		writeAPIError(c, http.StatusNotFound, msgRequestGone)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id":            row.ID,
		"client_name":   clientDisplayName(row.ClientName),
		"redirect_host": redirectHost(row.RedirectURI),
		"scopes":        []string(row.Scopes),
		"expires_at":    row.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

type decisionRequest struct {
	Approve bool     `json:"approve"`
	Scopes  []string `json:"scopes"`
}

func grantedScopes(requested, chosen []string) []string {
	out := []string{ScopeRead}
	for _, sc := range requested {
		if sc != ScopeRead && slices.Contains(chosen, sc) {
			out = append(out, sc)
		}
	}
	return out
}

func (s *Server) decide(c *gin.Context) {
	var req decisionRequest
	body, _ := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxFormBytes))
	if err := json.Unmarshal(body, &req); err != nil {
		writeAPIError(c, http.StatusBadRequest, "corpo inválido")
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		writeAPIError(c, http.StatusNotFound, msgRequestGone)
		return
	}
	ctx := c.Request.Context()
	uid := authentication.UserIDFromContext(ctx)

	var redirectTo, clientName string
	var approvedConn uuid.UUID
	var httpStatus int
	var msg string
	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row authRequestRow
		res := tx.Raw(authRequestSelect+` WHERE ar.id = ? FOR UPDATE OF ar`, id).Scan(&row)
		if res.Error != nil {
			return res.Error
		}
		now := s.now()
		if res.RowsAffected == 0 || !now.Before(row.ExpiresAt) {
			httpStatus, msg = http.StatusNotFound, msgRequestGone
			return nil
		}
		if row.Status != "PENDING" {
			httpStatus, msg = http.StatusConflict, "pedido de conexão já decidido"
			return nil
		}
		if !req.Approve {
			if err := tx.Exec(`UPDATE oauth_authorization_requests SET status = 'DENIED' WHERE id = ?`, id).Error; err != nil {
				return err
			}
			redirectTo = withQuery(row.RedirectURI, map[string]string{"error": "access_denied", "state": row.State})
			return nil
		}
		enabled, err := s.betaEnabled(ctx, tx, uid)
		if err != nil {
			return err
		}
		if !enabled {
			httpStatus, msg = http.StatusForbidden, msgNotInBeta
			return nil
		}
		if !s.recentLogin(ctx) {
			httpStatus, msg = http.StatusUnauthorized, msgReauth
			return nil
		}
		var connIDText string
		if err := tx.Raw(`
			INSERT INTO oauth_connections(client_id, user_id, scopes, resource)
			VALUES (?, ?, ?, ?) RETURNING id::text`,
			row.ClientID, uid, StringArray(grantedScopes(row.Scopes, req.Scopes)), row.Resource).Scan(&connIDText).Error; err != nil {
			return err
		}
		connID, err := uuid.Parse(connIDText)
		if err != nil {
			return err
		}
		code := randomToken()
		if err := tx.Exec(`
			UPDATE oauth_authorization_requests
			SET status = 'APPROVED', code_hash = ?, code_expires_at = ?, connection_id = ?
			WHERE id = ?`, hashToken(code), now.Add(codeTTL), connID, id).Error; err != nil {
			return err
		}
		redirectTo = withQuery(row.RedirectURI, map[string]string{"code": code, "state": row.State})
		approvedConn, clientName = connID, clientDisplayName(row.ClientName)
		return nil
	})
	if txErr != nil {
		log.ErrorContext(ctx, "mcp oauth consent", log.Err(txErr))
		writeAPIError(c, http.StatusInternalServerError, "erro interno")
		return
	}
	if msg != "" {
		writeAPIError(c, httpStatus, msg)
		return
	}
	if req.Approve {
		log.InfoContext(ctx, "mcp connection approved")
		go s.notifyConnection(context.WithoutCancel(ctx), uid, clientName, approvedConn)
	}
	c.JSON(http.StatusOK, gin.H{"redirect_to": redirectTo})
}
