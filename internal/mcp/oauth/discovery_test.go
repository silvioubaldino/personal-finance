package oauth_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"personal-finance/internal/mcp/oauth"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestServer_AuthorizationServerMetadata(t *testing.T) {
	type (
		input struct {
			publicBaseURL string
		}
		expected struct {
			issuer       string
			issSupported bool
			err          error
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should advertise the issuer parameter when the metadata is read": {
			input:    input{publicBaseURL: "https://mcp.test"},
			expected: expected{issuer: "https://mcp.test", issSupported: true},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			gin.SetMode(gin.TestMode)
			var (
				r      = gin.New()
				rec    = httptest.NewRecorder()
				output struct {
					Issuer       string `json:"issuer"`
					IssSupported bool   `json:"authorization_response_iss_parameter_supported"`
				}
			)
			oauth.New(nil, oauth.Config{PublicBaseURL: tc.input.publicBaseURL}).RegisterPublic(r)

			// Act
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil))
			err := json.Unmarshal(rec.Body.Bytes(), &output)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, tc.expected.issuer, output.Issuer)
			assert.Equal(t, tc.expected.issSupported, output.IssSupported)
		})
	}
}
