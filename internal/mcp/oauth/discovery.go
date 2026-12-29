package oauth

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func discoveryResponseHeaders(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=3600")
	c.Header("Access-Control-Allow-Origin", "*")
}

func (s *Server) protectedResource(c *gin.Context) {
	discoveryResponseHeaders(c)
	c.JSON(http.StatusOK, gin.H{
		"resource":                 s.cfg.Resource(),
		"authorization_servers":    []string{s.cfg.PublicBaseURL},
		"scopes_supported":         []string{ScopeRead, ScopeWrite},
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "Personal Finance",
	})
}

func (s *Server) authorizationServer(c *gin.Context) {
	discoveryResponseHeaders(c)
	base := s.cfg.PublicBaseURL
	c.JSON(http.StatusOK, gin.H{
		"issuer":                                         base,
		"authorization_endpoint":                         base + "/oauth/authorize",
		"token_endpoint":                                 base + "/oauth/token",
		"registration_endpoint":                          base + "/oauth/register",
		"revocation_endpoint":                            base + "/oauth/revoke",
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"revocation_endpoint_auth_methods_supported":     []string{"none"},
		"scopes_supported":                               []string{ScopeRead, ScopeWrite, scopeOffline},
		"authorization_response_iss_parameter_supported": true,
	})
}
