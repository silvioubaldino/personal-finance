package oauth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"personal-finance/internal/mcp/oauth"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestServer_ConnectInfo(t *testing.T) {
	type (
		input struct {
			cfg oauth.Config
		}
		expected struct {
			status       int
			body         string
			cacheControl string
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should return the mcp url and both directories": {
			input: input{cfg: oauth.Config{
				PublicBaseURL:       "https://mcp.test",
				DirectoryURLClaude:  "https://claude.ai/directory/pf",
				DirectoryURLChatGPT: "https://chatgpt.com/apps/pf",
			}},
			expected: expected{
				status:       http.StatusOK,
				body:         `{"mcp_url":"https://mcp.test/mcp","directories":{"claude":"https://claude.ai/directory/pf","chatgpt":"https://chatgpt.com/apps/pf"}}`,
				cacheControl: "public, max-age=300",
			},
		},
		"should return explicit nulls for directories not configured": {
			input: input{cfg: oauth.Config{PublicBaseURL: "https://mcp.test"}},
			expected: expected{
				status:       http.StatusOK,
				body:         `{"mcp_url":"https://mcp.test/mcp","directories":{"claude":null,"chatgpt":null}}`,
				cacheControl: "public, max-age=300",
			},
		},
		"should be unavailable without the public base url": {
			input: input{cfg: oauth.Config{}},
			expected: expected{
				status: http.StatusServiceUnavailable,
				body:   `{"error":"indisponível"}`,
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			gin.SetMode(gin.TestMode)
			r := gin.New()
			oauth.New(nil, tc.input.cfg).RegisterConnectInfo(r)
			rec := httptest.NewRecorder()

			// Act
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v2/mcp/connect-info", nil))

			// Assert
			assert.Equal(t, tc.expected.status, rec.Code)
			assert.JSONEq(t, tc.expected.body, rec.Body.String())
			assert.Equal(t, tc.expected.cacheControl, rec.Header().Get("Cache-Control"))
		})
	}
}
