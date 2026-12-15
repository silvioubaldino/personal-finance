package mcp_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mcpboot "personal-finance/internal/bootstrap/mcp"
	"personal-finance/internal/bootstrap/registry"
	"personal-finance/pkg/log"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

var connectInfoEnvKeys = []string{
	"MCP_PUBLIC_BASE_URL",
	"WEB_APP_URL",
	"MCP_ALLOWED_REDIRECT_URIS",
	"MCP_TRUSTED_PROXIES",
	"MCP_DCR_ORPHANS_PER_IP",
	"MCP_DIRECTORY_URL_CLAUDE",
	"MCP_DIRECTORY_URL_CHATGPT",
}

type levelRecorder struct {
	levels []string
}

func (l *levelRecorder) Debug(string, ...log.Field)   { l.levels = append(l.levels, "debug") }
func (l *levelRecorder) Info(string, ...log.Field)    { l.levels = append(l.levels, "info") }
func (l *levelRecorder) Warn(string, ...log.Field)    { l.levels = append(l.levels, "warn") }
func (l *levelRecorder) Error(string, ...log.Field)   { l.levels = append(l.levels, "error") }
func (l *levelRecorder) Fatal(string, ...log.Field)   { l.levels = append(l.levels, "fatal") }
func (l *levelRecorder) With(...log.Field) log.Logger { return l }

func TestSetup(t *testing.T) {
	type (
		input struct {
			method string
			path   string
			body   string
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
		"should not expose the admin beta route": {
			input:    input{method: http.MethodPut, path: "/admin/users/uid-a/mcp", body: `{"enabled":true}`},
			expected: expected{status: http.StatusNotFound},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			gin.SetMode(gin.TestMode)
			var (
				r   = gin.New()
				rec = httptest.NewRecorder()
			)
			mcpboot.Setup(r, registry.NewRegistry(nil))

			// Act
			r.ServeHTTP(rec, httptest.NewRequest(tc.input.method, tc.input.path, strings.NewReader(tc.input.body)))

			// Assert
			assert.Equal(t, tc.expected.status, rec.Code)
		})
	}
}

func TestSetupPublic_ConnectInfo(t *testing.T) {
	type (
		input struct {
			env map[string]string
		}
		expected struct {
			status       int
			body         string
			cacheControl string
			logLevels    []string
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should return the mcp url and the directories without login": {
			input: input{env: map[string]string{
				"MCP_PUBLIC_BASE_URL":       "https://mcp.test",
				"MCP_DIRECTORY_URL_CLAUDE":  "https://claude.ai/directory/pf",
				"MCP_DIRECTORY_URL_CHATGPT": "http://chatgpt.com/apps/pf",
			}},
			expected: expected{
				status:       http.StatusOK,
				body:         `{"mcp_url":"https://mcp.test/mcp","directories":{"claude":"https://claude.ai/directory/pf","chatgpt":null}}`,
				cacheControl: "public, max-age=300",
			},
		},
		"should stay available when the MCP server vars are missing or invalid": {
			input: input{env: map[string]string{
				"MCP_PUBLIC_BASE_URL":       "https://mcp.test",
				"MCP_ALLOWED_REDIRECT_URIS": "ftp://evil.example",
				"MCP_TRUSTED_PROXIES":       "not-an-ip",
				"MCP_DCR_ORPHANS_PER_IP":    "0",
			}},
			expected: expected{
				status:       http.StatusOK,
				body:         `{"mcp_url":"https://mcp.test/mcp","directories":{"claude":null,"chatgpt":null}}`,
				cacheControl: "public, max-age=300",
			},
		},
		"should be unavailable and warn when the public base url is missing": {
			input: input{env: map[string]string{
				"WEB_APP_URL":              "https://app.test",
				"MCP_DIRECTORY_URL_CLAUDE": "https://claude.ai/directory/pf",
			}},
			expected: expected{
				status:    http.StatusServiceUnavailable,
				body:      `{"error":"indisponível"}`,
				logLevels: []string{"warn"},
			},
		},
		"should be unavailable and warn when the public base url is invalid": {
			input: input{env: map[string]string{
				"MCP_PUBLIC_BASE_URL": "http://mcp.test",
				"WEB_APP_URL":         "https://app.test",
			}},
			expected: expected{
				status:    http.StatusServiceUnavailable,
				body:      `{"error":"indisponível"}`,
				logLevels: []string{"warn"},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			gin.SetMode(gin.TestMode)
			var (
				recorder = &levelRecorder{}
				previous = log.Global
				r        = gin.New()
				rec      = httptest.NewRecorder()
			)
			for _, key := range connectInfoEnvKeys {
				t.Setenv(key, tc.input.env[key])
			}
			log.SetGlobalLogger(recorder)
			t.Cleanup(func() { log.SetGlobalLogger(previous) })
			mcpboot.SetupPublic(r, registry.NewRegistry(nil))

			// Act
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v2/mcp/connect-info", nil))

			// Assert
			assert.Equal(t, tc.expected.status, rec.Code)
			assert.JSONEq(t, tc.expected.body, rec.Body.String())
			assert.Equal(t, tc.expected.cacheControl, rec.Header().Get("Cache-Control"))
			assert.Equal(t, tc.expected.logLevels, recorder.levels)
		})
	}
}
