package oauth

import (
	"encoding/json"
	"net/http"
	"slices"
	"unicode/utf8"

	"personal-finance/internal/mcp/safetext"

	"github.com/gin-gonic/gin"
)

type registerRequest struct {
	RedirectURIs            []string `json:"redirect_uris"`
	ClientName              string   `json:"client_name"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
}

func (s *Server) register(c *gin.Context) {
	var req registerRequest
	if err := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, maxFormBytes)).Decode(&req); err != nil {
		writeOAuthError(c, http.StatusBadRequest, "invalid_client_metadata", "JSON inválido")
		return
	}
	if len(req.RedirectURIs) == 0 {
		writeOAuthError(c, http.StatusBadRequest, "invalid_redirect_uri", "redirect_uris é obrigatório")
		return
	}
	for _, uri := range req.RedirectURIs {
		if validateRedirectURI(uri) != nil || !redirectAllowed(s.cfg.AllowedRedirectURIs, uri) {
			writeOAuthError(c, http.StatusBadRequest, "invalid_redirect_uri", "redirect_uri não permitido: "+uri)
			return
		}
	}
	req.ClientName = safetext.Clean(req.ClientName, 0)
	if utf8.RuneCountInString(req.ClientName) > maxClientNameRunes {
		writeOAuthError(c, http.StatusBadRequest, "invalid_client_metadata", "client_name deve ter até 100 caracteres")
		return
	}
	if m := req.TokenEndpointAuthMethod; m != "" && m != "none" {
		writeOAuthError(c, http.StatusBadRequest, "invalid_client_metadata", "token_endpoint_auth_method deve ser none")
		return
	}
	grants := []string{"authorization_code", "refresh_token"}
	if len(req.GrantTypes) > 0 {
		if !subset(req.GrantTypes, grants) {
			writeOAuthError(c, http.StatusBadRequest, "invalid_client_metadata", "grant_types não suportado")
			return
		}
		grants = req.GrantTypes
	}
	responses := []string{"code"}
	if len(req.ResponseTypes) > 0 {
		if !subset(req.ResponseTypes, responses) {
			writeOAuthError(c, http.StatusBadRequest, "invalid_client_metadata", "response_types não suportado")
			return
		}
		responses = req.ResponseTypes
	}

	ctx := c.Request.Context()
	s.MaybeCleanup(ctx)
	ip := c.ClientIP()
	if s.cfg.DCROrphansPerIP > 0 {
		mine, oldest, err := s.orphanClientsOfIP(ctx, ip)
		if err != nil {
			writeOAuthError(c, http.StatusInternalServerError, "server_error", "erro interno")
			return
		}
		if mine >= int64(s.cfg.DCROrphansPerIP) {
			retry := orphanClientTTL
			if oldest != nil {
				retry = oldest.Add(orphanClientTTL).Sub(s.now())
			}
			setRetryAfter(c, retry)
			writeOAuthError(c, http.StatusTooManyRequests, "rate_limited", "muitos registros sem uso deste IP; tente de novo depois do Retry-After")
			return
		}
	}
	n, err := s.countOrphanClients(ctx)
	if err == nil && n >= maxOrphanClients {
		if err = s.deleteOrphanClients(ctx); err == nil {
			n, err = s.countOrphanClients(ctx)
		}
	}
	if err != nil {
		writeOAuthError(c, http.StatusInternalServerError, "server_error", "erro interno")
		return
	}
	if n >= maxOrphanClients {
		writeOAuthError(c, http.StatusBadRequest, "invalid_client_metadata", "limite de clientes atingido")
		return
	}

	clientID := randomToken()
	now := s.now()
	var name any
	if req.ClientName != "" {
		name = req.ClientName
	}
	if err := s.db.WithContext(ctx).Exec(
		`INSERT INTO oauth_clients(client_id, client_name, redirect_uris, created_at, registered_ip) VALUES (?, ?, ?, ?, ?)`,
		clientID, name, StringArray(slices.Clone(req.RedirectURIs)), now, ip).Error; err != nil {
		writeOAuthError(c, http.StatusInternalServerError, "server_error", "erro interno")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, gin.H{
		"client_id":                  clientID,
		"client_id_issued_at":        now.Unix(),
		"client_name":                req.ClientName,
		"redirect_uris":              req.RedirectURIs,
		"token_endpoint_auth_method": "none",
		"grant_types":                grants,
		"response_types":             responses,
	})
}
