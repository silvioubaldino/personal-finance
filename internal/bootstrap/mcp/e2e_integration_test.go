package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"personal-finance/internal/bootstrap/registry"
	"personal-finance/internal/mcp/oauth"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/internal/plataform/database"
	"personal-finance/pkg/log"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	eBase     = "https://mcp.test"
	eWeb      = "https://app.test"
	eCallback = "https://claude.ai/api/mcp/auth_callback"
	eVerifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	eUser     = "uid-e2e"
	eOther    = "uid-e2e-other"
)

func TestIntegration_E2E_ConnectAndRead(t *testing.T) {
	dsn := os.Getenv("MCP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("MCP_TEST_DATABASE_URL não definida")
	}
	log.SetGlobalLogger(log.New(log.WithLevel("error")))
	gin.SetMode(gin.TestMode)
	require.NoError(t, database.RunMigrations(dsn, "file://../../../db/migrations/"))
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	seed(t, db)

	t.Setenv("MCP_PUBLIC_BASE_URL", eBase)
	t.Setenv("WEB_APP_URL", eWeb)
	engine, err := NewEngine(registry.NewRegistry(db), log.New(log.WithLevel("error")), stubClaims{})
	require.NoError(t, err)
	app := appRoutes(db, eUser)

	rec := do(engine, rpcReq("", "tools/list", nil))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Contains(t, rec.Header().Get("WWW-Authenticate"), eBase+"/.well-known/oauth-protected-resource")

	clientID := register(t, engine)
	reqID := authorize(t, engine, clientID)
	code := approve(t, app, reqID)
	access := exchange(t, engine, clientID, code)

	_, list := call(t, engine, access, "tools/list", nil)
	assert.Len(t, list["tools"], 12)

	_, wallets := call(t, engine, access, "tools/call", map[string]any{"name": "list_wallets", "arguments": map[string]any{}})
	ws := wallets["structuredContent"].(map[string]any)["wallets"].([]any)
	require.Len(t, ws, 1)
	assert.Equal(t, "Conta E2E", ws[0].(map[string]any)["name"])

	_, ctxOut := call(t, engine, access, "tools/call", map[string]any{"name": "get_context", "arguments": map[string]any{}})
	assert.Equal(t, "free", ctxOut["structuredContent"].(map[string]any)["plan"])

	_, summary := call(t, engine, access, "tools/call", map[string]any{"name": "get_financial_summary", "arguments": map[string]any{"from": "2026-11-01", "to": "2026-11-30"}})
	assert.Nil(t, summary["isError"], summary)

	_, mov := call(t, engine, access, "tools/call", map[string]any{"name": "list_movements", "arguments": map[string]any{"from": "2026-11-01", "to": "2026-11-30"}})
	assert.Nil(t, mov["isError"], mov)

	_, notFound := call(t, engine, access, "tools/call", map[string]any{"name": "get_movement", "arguments": map[string]any{"id": uuid.NewString()}})
	assert.Equal(t, true, notFound["isError"])

	for _, name := range []string{"list_categories", "list_credit_cards", "list_recurrent_movements"} {
		_, out := call(t, engine, access, "tools/call", map[string]any{"name": name, "arguments": map[string]any{}})
		assert.Nil(t, out["isError"], name, out)
	}
	for _, name := range []string{"list_invoices", "get_spending_by_category"} {
		_, out := call(t, engine, access, "tools/call", map[string]any{"name": name, "arguments": map[string]any{"from": "2026-11-01", "to": "2026-11-30"}})
		assert.Nil(t, out["isError"], name, out)
	}
	_, est := call(t, engine, access, "tools/call", map[string]any{"name": "get_estimates", "arguments": map[string]any{"month": 11, "year": 2026}})
	assert.Nil(t, est["isError"], est)

	var connID string
	require.NoError(t, db.Raw(`SELECT id::text FROM oauth_connections WHERE user_id = ? AND revoked_at IS NULL`, eUser).Scan(&connID).Error)
	del := do(app, httptest.NewRequest(http.MethodDelete, "/v2/mcp/connections/"+connID, nil))
	assert.Equal(t, http.StatusNoContent, del.Code)
	rec = do(engine, rpcReq(access, "tools/list", nil))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestIntegration_E2E_PlusAccountContext(t *testing.T) {
	dsn := os.Getenv("MCP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("MCP_TEST_DATABASE_URL não definida")
	}
	log.SetGlobalLogger(log.New(log.WithLevel("error")))
	gin.SetMode(gin.TestMode)
	require.NoError(t, database.RunMigrations(dsn, "file://../../../db/migrations/"))
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	seed(t, db)

	t.Setenv("MCP_PUBLIC_BASE_URL", eBase)
	t.Setenv("WEB_APP_URL", eWeb)
	engine, err := NewEngine(registry.NewRegistry(db), log.New(log.WithLevel("error")), stubClaims{eUser: authentication.PlanPlus})
	require.NoError(t, err)
	clientID := register(t, engine)
	code := approve(t, appRoutes(db, eUser), authorize(t, engine, clientID))
	access := exchange(t, engine, clientID, code)

	_, out := call(t, engine, access, "tools/call", map[string]any{"name": "get_context", "arguments": map[string]any{}})

	content := out["structuredContent"].(map[string]any)
	assert.Equal(t, "plus", content["plan"])
	assert.Equal(t, map[string]any{
		"wallets": float64(0), "credit_cards": float64(0), "movements_per_month": float64(0), "recurrences_per_month": float64(0),
	}, content["limits"])
}

func seed(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.Exec(`TRUNCATE oauth_clients, oauth_connections, oauth_authorization_requests, oauth_tokens CASCADE`).Error)
	require.NoError(t, db.Exec(`DELETE FROM wallets WHERE user_id IN (?, ?)`, eUser, eOther).Error)
	require.NoError(t, db.Exec(`DELETE FROM users WHERE id IN (?, ?)`, eUser, eOther).Error)
	require.NoError(t, db.Exec(`INSERT INTO users(id) VALUES (?), (?)`, eUser, eOther).Error)
	require.NoError(t, db.Exec(`INSERT INTO wallets(id, description, balance, user_id) VALUES (?, 'Conta E2E', 100, ?), (?, 'De outro', 5, ?)`,
		uuid.New(), eUser, uuid.New(), eOther).Error)
}

func appRoutes(db *gorm.DB, userID string) *gin.Engine {
	r := gin.New()
	r.Use(func(c *gin.Context) {
		ctx := authentication.ContextWithAuth(c.Request.Context(), authentication.AuthContext{UserID: userID, AuthTime: time.Now()})
		ctx = context.WithValue(ctx, authentication.UserID, userID) //nolint:staticcheck
		c.Request = c.Request.WithContext(ctx)
	})
	oauth.New(db, oauth.Config{}).RegisterApp(r)
	return r
}

func do(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func register(t *testing.T, h http.Handler) string {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"redirect_uris": []string{eCallback}, "client_name": "Claude"})
	rec := do(h, httptest.NewRequest(http.MethodPost, "/oauth/register", bytes.NewReader(b)))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var m map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &m))
	return m["client_id"].(string)
}

func authorize(t *testing.T, h http.Handler, clientID string) string {
	t.Helper()
	return authorizeScope(t, h, clientID, "finance:read")
}

func authorizeScope(t *testing.T, h http.Handler, clientID, scope string) string {
	t.Helper()
	sum := sha256.Sum256([]byte(eVerifier))
	q := url.Values{
		"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {eCallback},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
		"state": {"s"}, "scope": {scope}, "resource": {eBase + "/mcp"},
	}
	rec := do(h, httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+q.Encode(), nil))
	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
	u, _ := url.Parse(rec.Header().Get("Location"))
	require.Equal(t, "/conectar-ia", u.Path)
	return u.Query().Get("request_id")
}

func approve(t *testing.T, app http.Handler, reqID string) string {
	t.Helper()
	return approveScopes(t, app, reqID, `["finance:read"]`)
}

func approveScopes(t *testing.T, app http.Handler, reqID, scopes string) string {
	t.Helper()
	rec := do(app, httptest.NewRequest(http.MethodPost, "/v2/mcp/authorize/requests/"+reqID+"/decision",
		strings.NewReader(`{"approve":true,"scopes":`+scopes+`}`)))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var m map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &m))
	u, _ := url.Parse(m["redirect_to"])
	return u.Query().Get("code")
}

func exchange(t *testing.T, h http.Handler, clientID, code string) string {
	t.Helper()
	v := url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {eCallback},
		"client_id": {clientID}, "code_verifier": {eVerifier}, "resource": {eBase + "/mcp"},
	}
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := do(h, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var m map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &m))
	return m["access_token"].(string)
}

func rpcReq(token, method string, params any) *http.Request {
	if params == nil {
		params = map[string]any{}
	}
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req
}

func call(t *testing.T, h http.Handler, token, method string, params any) (int, map[string]any) {
	t.Helper()
	rec := do(h, rpcReq(token, method, params))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var m map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &m), rec.Body.String())
	res, ok := m["result"].(map[string]any)
	require.True(t, ok, rec.Body.String())
	return rec.Code, res
}

func TestIntegration_E2E_EngineHardening(t *testing.T) {
	dsn := os.Getenv("MCP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("MCP_TEST_DATABASE_URL não definida")
	}
	log.SetGlobalLogger(log.New(log.WithLevel("error")))
	gin.SetMode(gin.TestMode)
	require.NoError(t, database.RunMigrations(dsn, "file://../../../db/migrations/"))
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	t.Setenv("MCP_PUBLIC_BASE_URL", eBase)
	t.Setenv("WEB_APP_URL", eWeb)
	engine, err := NewEngine(registry.NewRegistry(db), log.New(log.WithLevel("error")), stubClaims{})
	require.NoError(t, err)

	serve := func(method, path, origin, xff string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader("grant_type=x"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.RemoteAddr = "169.254.8.129:5000"
		req.Header.Set("X-Forwarded-For", xff)
		req.Header.Set("Origin", origin)
		return do(engine, req)
	}

	for _, path := range []string{"/oauth/token", "/oauth/register", "/oauth/revoke", "/mcp"} {
		rec := serve(http.MethodPost, path, "https://evil.example", "203.0.113.50")
		assert.Equal(t, http.StatusForbidden, rec.Code, path)
		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"), path)
	}
	ok := serve(http.MethodPost, "/oauth/token", "https://claude.ai", "203.0.113.50")
	assert.Equal(t, http.StatusBadRequest, ok.Code)
	assert.Equal(t, "https://claude.ai", ok.Header().Get("Access-Control-Allow-Origin"))
	assert.Empty(t, ok.Header().Get("Access-Control-Allow-Credentials"))

	for i := 0; i < 120; i++ {
		serve(http.MethodPost, "/oauth/token", "", "198.51.100."+strings.Repeat("1", i%3+1)+", 203.0.113.60")
	}
	limited := serve(http.MethodPost, "/oauth/token", "", "198.51.100.77, 203.0.113.60")
	other := serve(http.MethodPost, "/oauth/token", "", "203.0.113.61")

	assert.Equal(t, http.StatusTooManyRequests, limited.Code)
	assert.NotEmpty(t, limited.Header().Get("Retry-After"))
	assert.Equal(t, http.StatusBadRequest, other.Code)
}
