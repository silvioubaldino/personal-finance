package oauth_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"personal-finance/internal/mcp/oauth"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func newGuardEngine(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	_ = r.SetTrustedProxies([]string{"169.254.0.0/16"})
	r.RemoteIPHeaders = []string{"X-Forwarded-For"}
	oauth.New(nil, oauth.Config{PublicBaseURL: "https://mcp.test", WebAppURL: "https://app.test"}).RegisterPublic(r)
	return r
}

func TestServer_OriginAndCORS(t *testing.T) {
	type (
		input struct {
			method string
			path   string
			origin string
			body   string
		}
		expected struct {
			status       int
			allowOrigin  string
			allowMethods string
			credentials  string
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should answer 403 on token when the origin is unknown": {
			input:    input{method: http.MethodPost, path: "/oauth/token", origin: "https://evil.example", body: "grant_type=x"},
			expected: expected{status: http.StatusForbidden},
		},
		"should answer 403 on register when the origin is unknown": {
			input:    input{method: http.MethodPost, path: "/oauth/register", origin: "https://evil.example", body: "{}"},
			expected: expected{status: http.StatusForbidden},
		},
		"should answer 403 on revoke when the origin is unknown": {
			input:    input{method: http.MethodPost, path: "/oauth/revoke", origin: "https://evil.example", body: "token=x"},
			expected: expected{status: http.StatusForbidden},
		},
		"should answer 403 on the preflight of token when the origin is unknown": {
			input:    input{method: http.MethodOptions, path: "/oauth/token", origin: "https://evil.example"},
			expected: expected{status: http.StatusForbidden},
		},
		"should pass token without origin and without CORS headers": {
			input:    input{method: http.MethodPost, path: "/oauth/token", body: "grant_type=x"},
			expected: expected{status: http.StatusBadRequest},
		},
		"should echo an allowlisted origin on token without credentials": {
			input:    input{method: http.MethodPost, path: "/oauth/token", origin: "https://claude.ai", body: "grant_type=x"},
			expected: expected{status: http.StatusBadRequest, allowOrigin: "https://claude.ai"},
		},
		"should answer the preflight of register for the web app origin": {
			input:    input{method: http.MethodOptions, path: "/oauth/register", origin: "https://app.test"},
			expected: expected{status: http.StatusNoContent, allowOrigin: "https://app.test", allowMethods: "POST, OPTIONS"},
		},
		"should answer the preflight of revoke for chatgpt": {
			input:    input{method: http.MethodOptions, path: "/oauth/revoke", origin: "https://chatgpt.com"},
			expected: expected{status: http.StatusNoContent, allowOrigin: "https://chatgpt.com", allowMethods: "POST, OPTIONS"},
		},
		"should not add CORS to authorize": {
			input:    input{method: http.MethodGet, path: "/oauth/authorize", origin: "https://claude.ai"},
			expected: expected{status: http.StatusBadRequest},
		},
		"should not reject authorize by origin": {
			input:    input{method: http.MethodGet, path: "/oauth/authorize", origin: "https://evil.example"},
			expected: expected{status: http.StatusBadRequest},
		},
		"should open discovery to any origin": {
			input:    input{method: http.MethodOptions, path: "/.well-known/oauth-authorization-server", origin: "https://evil.example"},
			expected: expected{status: http.StatusNoContent, allowOrigin: "*", allowMethods: "GET, OPTIONS"},
		},
		"should open the protected resource metadata to any origin": {
			input:    input{method: http.MethodGet, path: "/.well-known/oauth-protected-resource", origin: "https://evil.example"},
			expected: expected{status: http.StatusOK, allowOrigin: "*"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			r := newGuardEngine(t)
			req := httptest.NewRequest(tc.input.method, tc.input.path, strings.NewReader(tc.input.body))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Origin", tc.input.origin)
			rec := httptest.NewRecorder()

			// Act
			r.ServeHTTP(rec, req)

			// Assert
			assert.Equal(t, tc.expected.status, rec.Code)
			assert.Equal(t, tc.expected.allowOrigin, rec.Header().Get("Access-Control-Allow-Origin"))
			assert.Equal(t, tc.expected.allowMethods, rec.Header().Get("Access-Control-Allow-Methods"))
			assert.Equal(t, tc.expected.credentials, rec.Header().Get("Access-Control-Allow-Credentials"))
		})
	}
}

func TestServer_IPRateLimit(t *testing.T) {
	type (
		input struct {
			method  string
			path    string
			body    string
			limit   int
			xff     string
			otherIP string
		}
		expected struct {
			blockedStatus int
			otherStatus   int
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should limit authorize to 30 per minute per IP": {
			input:    input{method: http.MethodGet, path: "/oauth/authorize", limit: 30, xff: "203.0.113.7", otherIP: "203.0.113.8"},
			expected: expected{blockedStatus: http.StatusTooManyRequests, otherStatus: http.StatusBadRequest},
		},
		"should limit register to 60 per minute per IP": {
			input:    input{method: http.MethodPost, path: "/oauth/register", body: "{", limit: 60, xff: "203.0.113.7", otherIP: "203.0.113.8"},
			expected: expected{blockedStatus: http.StatusTooManyRequests, otherStatus: http.StatusBadRequest},
		},
		"should limit token to 120 per minute per IP": {
			input:    input{method: http.MethodPost, path: "/oauth/token", body: "grant_type=x", limit: 120, xff: "203.0.113.7", otherIP: "203.0.113.8"},
			expected: expected{blockedStatus: http.StatusTooManyRequests, otherStatus: http.StatusBadRequest},
		},
		"should limit revoke to 60 per minute per IP": {
			input:    input{method: http.MethodPost, path: "/oauth/revoke", body: "token=x", limit: 60, xff: "203.0.113.7", otherIP: "203.0.113.8"},
			expected: expected{blockedStatus: http.StatusTooManyRequests, otherStatus: http.StatusOK},
		},
		"should not let a spoofed leftmost X-Forwarded-For entry dodge the limit": {
			input:    input{method: http.MethodPost, path: "/oauth/token", body: "grant_type=x", limit: 120, xff: "198.51.100.99, 203.0.113.7", otherIP: "203.0.113.8"},
			expected: expected{blockedStatus: http.StatusTooManyRequests, otherStatus: http.StatusBadRequest},
		},
	}

	serve := func(r *gin.Engine, method, path, body, xff string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.RemoteAddr = "169.254.8.129:4000"
		req.Header.Set("X-Forwarded-For", xff)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			r := newGuardEngine(t)
			for i := 0; i < tc.input.limit; i++ {
				serve(r, tc.input.method, tc.input.path, tc.input.body, "198.51.100."+string(rune('0'+i%10))+", 203.0.113.7")
			}

			// Act
			blocked := serve(r, tc.input.method, tc.input.path, tc.input.body, tc.input.xff)
			other := serve(r, tc.input.method, tc.input.path, tc.input.body, tc.input.otherIP)

			// Assert
			assert.Equal(t, tc.expected.blockedStatus, blocked.Code)
			assert.Regexp(t, `^(59|60)$`, blocked.Header().Get("Retry-After"))
			assert.Equal(t, tc.expected.otherStatus, other.Code)
			assert.Empty(t, other.Header().Get("Retry-After"))
		})
	}
}

func TestServer_IPRateLimitGroupsIPv6By64(t *testing.T) {
	type (
		input struct {
			seedIP  string
			probeIP string
		}
		expected struct {
			status int
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should block another address in the same IPv6 /64": {
			input:    input{seedIP: "2001:db8:1:2::10", probeIP: "2001:db8:1:2:ffff::1"},
			expected: expected{status: http.StatusTooManyRequests},
		},
		"should not block an address in another IPv6 /64": {
			input:    input{seedIP: "2001:db8:1:2::10", probeIP: "2001:db8:1:3::10"},
			expected: expected{status: http.StatusBadRequest},
		},
		"should treat an IPv4-mapped IPv6 address as the IPv4 address": {
			input:    input{seedIP: "203.0.113.7", probeIP: "::ffff:203.0.113.7"},
			expected: expected{status: http.StatusTooManyRequests},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			r := newGuardEngine(t)
			send := func(ip string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader("grant_type=x"))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				req.RemoteAddr = "169.254.8.129:4000"
				req.Header.Set("X-Forwarded-For", ip)
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)
				return rec
			}
			for i := 0; i < 120; i++ {
				send(tc.input.seedIP)
			}

			// Act
			rec := send(tc.input.probeIP)

			// Assert
			assert.Equal(t, tc.expected.status, rec.Code)
		})
	}
}
