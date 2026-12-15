package mcp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHandler_OriginAndCORS(t *testing.T) {
	type (
		input struct {
			method string
			origin string
			token  string
		}
		expected struct {
			status       int
			allowOrigin  string
			allowMethods string
			expose       string
			credentials  string
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should answer 403 without CORS headers when the origin is unknown": {
			input:    input{method: http.MethodPost, origin: "https://evil.example", token: tokRead},
			expected: expected{status: http.StatusForbidden},
		},
		"should answer 403 on the preflight when the origin is unknown": {
			input:    input{method: http.MethodOptions, origin: "https://evil.example"},
			expected: expected{status: http.StatusForbidden},
		},
		"should pass a server-to-server call without origin and without CORS headers": {
			input:    input{method: http.MethodPost, token: tokRead},
			expected: expected{status: http.StatusBadRequest},
		},
		"should echo an allowlisted origin without credentials": {
			input:    input{method: http.MethodPost, origin: "https://claude.ai", token: tokRead},
			expected: expected{status: http.StatusBadRequest, allowOrigin: "https://claude.ai", expose: "WWW-Authenticate, Mcp-Session-Id"},
		},
		"should expose WWW-Authenticate on a 401 to an allowlisted origin": {
			input:    input{method: http.MethodPost, origin: "https://chatgpt.com"},
			expected: expected{status: http.StatusUnauthorized, allowOrigin: "https://chatgpt.com", expose: "WWW-Authenticate, Mcp-Session-Id"},
		},
		"should answer the preflight for the web app origin": {
			input:    input{method: http.MethodOptions, origin: "https://app.test"},
			expected: expected{status: http.StatusNoContent, allowOrigin: "https://app.test", allowMethods: "POST, OPTIONS", expose: "WWW-Authenticate, Mcp-Session-Id"},
		},
		"should answer the preflight without origin as a plain 204": {
			input:    input{method: http.MethodOptions},
			expected: expected{status: http.StatusNoContent},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			h := newTestHandler(&fakeWallets{})
			req := httptest.NewRequest(tc.input.method, "/mcp", strings.NewReader(`{}`))
			req.Header.Set("Origin", tc.input.origin)
			req.Header.Set("Authorization", "Bearer "+tc.input.token)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			// Act
			h.ServeHTTP(rec, req)

			// Assert
			assert.Equal(t, tc.expected.status, rec.Code)
			assert.Equal(t, tc.expected.allowOrigin, rec.Header().Get("Access-Control-Allow-Origin"))
			assert.Equal(t, tc.expected.allowMethods, rec.Header().Get("Access-Control-Allow-Methods"))
			assert.Equal(t, tc.expected.expose, rec.Header().Get("Access-Control-Expose-Headers"))
			assert.Equal(t, tc.expected.credentials, rec.Header().Get("Access-Control-Allow-Credentials"))
		})
	}
}
