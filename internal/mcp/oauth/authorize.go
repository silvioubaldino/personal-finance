package oauth

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
)

var pkceChallengeRE = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

type clientRow struct {
	ClientID     string      `gorm:"column:client_id"`
	ClientName   *string     `gorm:"column:client_name"`
	RedirectURIs StringArray `gorm:"column:redirect_uris"`
}

func (s *Server) findClient(ctx context.Context, clientID string) (*clientRow, error) {
	var c clientRow
	res := s.db.WithContext(ctx).Raw(
		`SELECT client_id, client_name, redirect_uris FROM oauth_clients WHERE client_id = ?`, clientID).Scan(&c)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, nil
	}
	return &c, nil
}

func redirectError(c *gin.Context, redirectURI, state, code, desc string) {
	c.Redirect(http.StatusFound, withQuery(redirectURI, map[string]string{"error": code, "error_description": desc, "state": state}))
}

func withQuery(rawURL string, params map[string]string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	q := u.Query()
	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// authorize valida o pedido e manda o navegador para a tela de consentimento do web.
// Camada 1 (client_id/redirect_uri inválidos) nunca redireciona; as demais voltam ao cliente.
func (s *Server) authorize(c *gin.Context) {
	q := c.Request.URL.Query()
	invalidLink := func() { c.String(http.StatusBadRequest, "link de conexão inválido") }

	clientID, redirectURI := q.Get("client_id"), q.Get("redirect_uri")
	if clientID == "" || redirectURI == "" {
		invalidLink()
		return
	}
	client, err := s.findClient(c.Request.Context(), clientID)
	if err != nil {
		c.String(http.StatusInternalServerError, "erro interno")
		return
	}
	if client == nil || !redirectAllowed(client.RedirectURIs, redirectURI) || !redirectAllowed(s.cfg.AllowedRedirectURIs, redirectURI) {
		invalidLink()
		return
	}

	state := q.Get("state")
	if q.Get("response_type") != "code" {
		redirectError(c, redirectURI, state, "unsupported_response_type", "response_type deve ser code")
		return
	}
	challenge := q.Get("code_challenge")
	if !pkceChallengeRE.MatchString(challenge) {
		redirectError(c, redirectURI, state, "invalid_request", "code_challenge ausente ou inválido")
		return
	}
	if q.Get("code_challenge_method") != "S256" {
		redirectError(c, redirectURI, state, "invalid_request", "code_challenge_method deve ser S256")
		return
	}
	if state == "" {
		redirectError(c, redirectURI, "", "invalid_request", "state é obrigatório")
		return
	}
	scopes, ok := normalizeScopes(parseScopes(q.Get("scope")))
	if !ok {
		redirectError(c, redirectURI, state, "invalid_scope", "scope deve ser finance:read, finance:write ou offline_access")
		return
	}
	// AYD-008 §1: resource obrigatório (RFC 8707), sempre o /mcp.
	if q.Get("resource") != s.cfg.Resource() {
		redirectError(c, redirectURI, state, "invalid_target", "resource ausente ou inválido")
		return
	}

	var id string
	if err := s.db.WithContext(c.Request.Context()).Raw(`
		INSERT INTO oauth_authorization_requests(client_id, redirect_uri, state, code_challenge, scopes, resource, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id::text`,
		clientID, redirectURI, state, challenge, StringArray(scopes), s.cfg.Resource(),
		s.now().Add(authRequestTTL)).Scan(&id).Error; err != nil || id == "" {
		redirectError(c, redirectURI, state, "server_error", "erro interno")
		return
	}
	c.Redirect(http.StatusFound, s.cfg.WebAppURL+"/conectar-ia?request_id="+url.QueryEscape(id))
}

func redirectHost(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return strings.TrimSpace(uri)
	}
	return u.Host
}
