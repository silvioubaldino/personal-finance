package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	ScopeRead    = "finance:read"
	ScopeWrite   = "finance:write"
	scopeOffline = "offline_access"

	accessTokenTTL     = time.Hour
	refreshTokenTTL    = 30 * 24 * time.Hour
	authRequestTTL     = 10 * time.Minute
	codeTTL            = 5 * time.Minute
	maxClients         = 500
	orphanClientTTL    = 24 * time.Hour
	lastUsedResolution = time.Minute
	maxFormBytes       = 64 << 10
)

// Server é o servidor de autorização (e o verificador de tokens do /mcp).
type Server struct {
	cfg Config
	db  *gorm.DB
	now func() time.Time

	lastCleanup atomic.Int64
}

func New(db *gorm.DB, cfg Config) *Server {
	return &Server{cfg: cfg, db: db, now: time.Now}
}

func (s *Server) Config() Config { return s.cfg }

// RegisterPublic registra discovery e endpoints OAuth (sem autenticação) — serviço api-mcp.
func (s *Server) RegisterPublic(r gin.IRoutes) {
	r.GET("/.well-known/oauth-protected-resource", s.protectedResource)
	r.GET("/.well-known/oauth-protected-resource/mcp", s.protectedResource)
	r.GET("/.well-known/oauth-authorization-server", s.authorizationServer)
	r.POST("/oauth/register", s.register)
	r.GET("/oauth/authorize", s.authorize)
	r.POST("/oauth/token", s.token)
	r.POST("/oauth/revoke", s.revoke)
}

// RegisterApp registra as rotas chamadas pelo app (web/mobile), atrás do middleware Firebase.
func (s *Server) RegisterApp(r gin.IRoutes) {
	r.GET("/v2/mcp/authorize/requests/:id", s.getAuthorizationRequest)
	r.POST("/v2/mcp/authorize/requests/:id/decision", s.decide)
	r.GET("/v2/mcp/connections", s.listConnections)
	r.DELETE("/v2/mcp/connections/:id", s.deleteConnection)
	r.DELETE("/v2/mcp/connections", s.deleteAllConnections)
}

// RegisterAdmin registra o liga/desliga do beta (grupo /admin, já protegido por AdminAuth).
func (s *Server) RegisterAdmin(r gin.IRoutes) {
	r.PUT("/users/:id/mcp", s.setBeta)
}

// RegisterJobs registra a limpeza diária (grupo /jobs, protegido por x-api-key).
func (s *Server) RegisterJobs(r gin.IRoutes) {
	r.POST("/mcp-cleanup", func(c *gin.Context) {
		s.Cleanup(c.Request.Context())
		c.Status(http.StatusNoContent)
	})
}

func randomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

type oauthError struct {
	Code string `json:"error"`
	Desc string `json:"error_description,omitempty"`
}

func writeOAuthError(c *gin.Context, status int, code, desc string) {
	c.JSON(status, oauthError{Code: code, Desc: desc})
}

func writeAPIError(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"error": msg})
}

func parseScopes(raw string) []string { return strings.Fields(raw) }

// normalizeScopes valida o pedido. Sem escopo pedido → só leitura (escrita é opt-in, AYD-008 §1).
func normalizeScopes(requested []string) ([]string, bool) {
	hasWrite := false
	for _, sc := range requested {
		switch sc {
		case ScopeRead, scopeOffline:
		case ScopeWrite:
			hasWrite = true
		default:
			return nil, false
		}
	}
	out := []string{ScopeRead}
	if hasWrite {
		out = append(out, ScopeWrite)
	}
	return out, true
}

func subset(sub, of []string) bool {
	for _, s := range sub {
		if !slices.Contains(of, s) {
			return false
		}
	}
	return true
}
