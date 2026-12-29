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

func (s *Server) redirectError(c *gin.Context, redirectURI, state, code, desc string) {
	c.Redirect(http.StatusFound, authorizationResponse(s.cfg.PublicBaseURL, redirectURI, state,
		map[string]string{"error": code, "error_description": desc}))
}

// authorizationResponse é o único ponto que monta a resposta devolvida ao redirect_uri do cliente;
// toda resposta leva o iss (RFC 9207).
func authorizationResponse(issuer, redirectURI, state string, params map[string]string) string {
	u, err := url.Parse(redirectURI)
	if err != nil {
		return redirectURI
	}
	q := u.Query()
	for k, v := range params {
		q.Set(k, v)
	}
	if state != "" {
		q.Set("state", state)
	}
	q.Set("iss", issuer)
	u.RawQuery = q.Encode()
	return u.String()
}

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
		s.redirectError(c, redirectURI, state, "unsupported_response_type", "response_type deve ser code")
		return
	}
	challenge := q.Get("code_challenge")
	if !pkceChallengeRE.MatchString(challenge) {
		s.redirectError(c, redirectURI, state, "invalid_request", "code_challenge ausente ou inválido")
		return
	}
	if q.Get("code_challenge_method") != "S256" {
		s.redirectError(c, redirectURI, state, "invalid_request", "code_challenge_method deve ser S256")
		return
	}
	if state == "" {
		s.redirectError(c, redirectURI, "", "invalid_request", "state é obrigatório")
		return
	}
	scopes, ok := normalizeScopes(parseScopes(q.Get("scope")))
	if !ok {
		s.redirectError(c, redirectURI, state, "invalid_scope", "scope deve ser finance:read, finance:write ou offline_access")
		return
	}
	if q.Get("resource") != s.cfg.Resource() {
		s.redirectError(c, redirectURI, state, "invalid_target", "resource ausente ou inválido")
		return
	}

	var id string
	if err := s.db.WithContext(c.Request.Context()).Raw(`
		INSERT INTO oauth_authorization_requests(client_id, redirect_uri, state, code_challenge, scopes, resource, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id::text`,
		clientID, redirectURI, state, challenge, StringArray(scopes), s.cfg.Resource(),
		s.now().Add(authRequestTTL)).Scan(&id).Error; err != nil || id == "" {
		s.redirectError(c, redirectURI, state, "server_error", "erro interno")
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
