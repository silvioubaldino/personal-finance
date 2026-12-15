package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"personal-finance/internal/bootstrap/registry"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetup_AdminBetaRouteIsGone(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	Setup(r, registry.NewRegistry(nil))

	rec := do(r, httptest.NewRequest(http.MethodPut, "/admin/users/uid-a/mcp", strings.NewReader(`{"enabled":true}`)))

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestSetupPublic_ConnectInfoWithoutLogin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("MCP_PUBLIC_BASE_URL", "https://mcp.test")
	t.Setenv("WEB_APP_URL", "https://app.test")
	t.Setenv("MCP_DIRECTORY_URL_CLAUDE", "https://claude.ai/directory/pf")
	t.Setenv("MCP_DIRECTORY_URL_CHATGPT", "http://chatgpt.com/apps/pf")
	r := gin.New()
	SetupPublic(r, registry.NewRegistry(nil))

	rec := do(r, httptest.NewRequest(http.MethodGet, "/v2/mcp/connect-info", nil))

	var got map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "public, max-age=300", rec.Header().Get("Cache-Control"))
	assert.Equal(t, map[string]any{
		"mcp_url":     "https://mcp.test/mcp",
		"directories": map[string]any{"claude": "https://claude.ai/directory/pf", "chatgpt": nil},
	}, got)
}
