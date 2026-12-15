package app_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"personal-finance/internal/app"
	"personal-finance/pkg/log"

	"firebase.google.com/go/v4/auth"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func newMockDB(t *testing.T) *gorm.DB {
	t.Helper()
	sqlDB, _, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	require.NoError(t, err)
	return db
}

func rejectAll(c *gin.Context) {
	c.AbortWithStatus(http.StatusUnauthorized)
}

func TestNew_McpRoutesAuthentication(t *testing.T) {
	type (
		input struct {
			path string
		}
		expected struct {
			status int
			err    error
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should serve connect-info before the auth middleware": {
			input:    input{path: "/v2/mcp/connect-info"},
			expected: expected{status: http.StatusOK},
		},
		"should require login for the mcp connections": {
			input:    input{path: "/v2/mcp/connections"},
			expected: expected{status: http.StatusUnauthorized},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			t.Setenv("MCP_PUBLIC_BASE_URL", "https://mcp.test")
			var (
				mockAuth = &MockAuthenticator{}
				rec      = httptest.NewRecorder()
			)
			defer mockAuth.AssertExpectations(t)
			mockAuth.On("Authenticate").Return(gin.HandlerFunc(rejectAll))
			mockAuth.On("AuthClient").Return((*auth.Client)(nil))

			// Act
			r, err := app.New(app.Config{DB: newMockDB(t), Authenticator: mockAuth, Logger: log.New(log.WithLevel("error"))})
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.input.path, nil))

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.status, rec.Code)
		})
	}
}
