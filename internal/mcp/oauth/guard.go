package oauth

import (
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"personal-finance/internal/mcp/ratelimit"

	"github.com/gin-gonic/gin"
)

const (
	authorizePerMinute = 30
	registerPerMinute  = 60
	tokenPerMinute     = 120
	revokePerMinute    = 60

	ipv6KeyBits = 64

	corsMaxAge            = "600"
	formCORSHeaders       = "Content-Type"
	discoveryAllowHeaders = "Content-Type, Mcp-Protocol-Version"
)

type ipLimiters struct {
	authorize, register, token, revoke *ratelimit.Limiter[string]
}

func newIPLimiters() ipLimiters {
	return ipLimiters{
		authorize: ratelimit.New[string](authorizePerMinute, time.Minute),
		register:  ratelimit.New[string](registerPerMinute, time.Minute),
		token:     ratelimit.New[string](tokenPerMinute, time.Minute),
		revoke:    ratelimit.New[string](revokePerMinute, time.Minute),
	}
}

func (c Config) ApplyCORS(h http.Header, origin, methods, allowHeaders, expose string) {
	if origin == "" {
		return
	}
	h.Set("Access-Control-Allow-Origin", origin)
	h.Add("Vary", "Origin")
	if methods != "" {
		h.Set("Access-Control-Allow-Methods", methods)
	}
	if allowHeaders != "" {
		h.Set("Access-Control-Allow-Headers", allowHeaders)
	}
	if expose != "" {
		h.Set("Access-Control-Expose-Headers", expose)
	}
}

func (s *Server) originGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if origin := c.GetHeader("Origin"); origin != "" && !s.cfg.OriginAllowed(origin) {
			writeAPIError(c, http.StatusForbidden, "origin não permitida")
			c.Abort()
		}
	}
}

func (s *Server) corsGuard(methods, allowHeaders string) gin.HandlerFunc {
	return func(c *gin.Context) {
		s.cfg.ApplyCORS(c.Writer.Header(), c.GetHeader("Origin"), "", "", "Retry-After")
		if c.Request.Method != http.MethodOptions {
			return
		}
		if c.GetHeader("Origin") != "" {
			c.Header("Access-Control-Allow-Methods", methods)
			c.Header("Access-Control-Allow-Headers", allowHeaders)
			c.Header("Access-Control-Max-Age", corsMaxAge)
		}
		c.AbortWithStatus(http.StatusNoContent)
	}
}

func discoveryPreflight(c *gin.Context) {
	c.Header("Access-Control-Allow-Origin", "*")
	c.Header("Access-Control-Allow-Methods", "GET, OPTIONS")
	c.Header("Access-Control-Allow-Headers", discoveryAllowHeaders)
	c.Header("Access-Control-Max-Age", corsMaxAge)
	c.Status(http.StatusNoContent)
}

func (s *Server) ipLimit(l *ratelimit.Limiter[string], page bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		ok, retry := l.Check(clientKey(c), s.now())
		if ok {
			return
		}
		setRetryAfter(c, retry)
		if page {
			c.String(http.StatusTooManyRequests, "muitas tentativas; aguarde um instante e tente de novo")
		} else {
			writeOAuthError(c, http.StatusTooManyRequests, "rate_limited", "muitas requisições; tente de novo depois do Retry-After")
		}
		c.Abort()
	}
}

func setRetryAfter(c *gin.Context, d time.Duration) {
	secs := int(math.Ceil(d.Seconds()))
	if secs < 1 {
		secs = 1
	}
	c.Header("Retry-After", strconv.Itoa(secs))
}

func clientKey(c *gin.Context) string {
	ip := c.ClientIP()
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}
	prefix, err := addr.Prefix(ipv6KeyBits)
	if err != nil {
		return ip
	}
	return prefix.String()
}
