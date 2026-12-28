package oauth

import (
	"context"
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
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	ScopeRead    = "finance:read"
	ScopeWrite   = "finance:write"
	scopeOffline = "offline_access"

	accessTokenTTL          = time.Hour
	refreshTokenTTL         = 30 * 24 * time.Hour
	authRequestTTL          = 10 * time.Minute
	codeTTL                 = 5 * time.Minute
	refreshReuseTolerance   = 30 * time.Second
	recentLoginWindow       = 5 * time.Minute
	listRevokedWindowMonths = 12
	maxOrphanClients        = 500
	orphanClientTTL         = time.Hour
	lastUsedResolution      = time.Minute
	maxFormBytes            = 64 << 10
)

type Server struct {
	cfg Config
	db  *gorm.DB
	now func() time.Time

	limits   ipLimiters
	notifier ConnectionNotifier
	plans    *Plans

	lastCleanup atomic.Int64
}

type ConnectionNotifier interface {
	ConnectionCreated(ctx context.Context, userID, clientName string, connectionID uuid.UUID) error
}

func New(db *gorm.DB, cfg Config) *Server {
	return &Server{cfg: cfg, db: db, now: time.Now, limits: newIPLimiters()}
}

func (s *Server) WithNotifier(n ConnectionNotifier) *Server {
	s.notifier = n
	return s
}

func (s *Server) WithPlans(p *Plans) *Server {
	s.plans = p
	return s
}

func (s *Server) Config() Config { return s.cfg }

func (s *Server) RegisterPublic(r gin.IRoutes) {
	for path, h := range map[string]gin.HandlerFunc{
		"/.well-known/oauth-protected-resource":     s.protectedResource,
		"/.well-known/oauth-protected-resource/mcp": s.protectedResource,
		"/.well-known/oauth-authorization-server":   s.authorizationServer,
	} {
		r.GET(path, h)
		r.OPTIONS(path, discoveryPreflight)
	}
	r.GET("/oauth/authorize", s.ipLimit(s.limits.authorize, true), s.authorize)

	endpoints := []struct {
		path    string
		handler gin.HandlerFunc
		limit   gin.HandlerFunc
	}{
		{"/oauth/register", s.register, s.ipLimit(s.limits.register, false)},
		{"/oauth/token", s.token, s.ipLimit(s.limits.token, false)},
		{"/oauth/revoke", s.revoke, s.ipLimit(s.limits.revoke, false)},
	}
	for _, e := range endpoints {
		guards := []gin.HandlerFunc{s.originGuard(), s.corsGuard("POST, OPTIONS", formCORSHeaders)}
		if e.limit != nil {
			guards = append(guards, e.limit)
		}
		r.OPTIONS(e.path, append(guards[:2:2], func(c *gin.Context) { c.Status(http.StatusNoContent) })...)
		r.POST(e.path, append(guards, e.handler)...)
	}
}

func (s *Server) RegisterApp(r gin.IRoutes) {
	r.GET("/v2/mcp/authorize/requests/:id", s.getAuthorizationRequest)
	r.POST("/v2/mcp/authorize/requests/:id/decision", s.decide)
	r.GET("/v2/mcp/connections", s.listConnections)
	r.GET("/v2/mcp/connections/:id/activity", s.connectionActivity)
	r.DELETE("/v2/mcp/connections/:id", s.deleteConnection)
	r.DELETE("/v2/mcp/connections", s.deleteAllConnections)
}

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
