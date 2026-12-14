package oauth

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
	"sync"
	"testing"
	"time"

	"personal-finance/internal/plataform/authentication"
	"personal-finance/internal/plataform/database"
	"personal-finance/pkg/log"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	tBase     = "https://mcp.test"
	tWeb      = "https://app.test"
	tCallback = "https://claude.ai/api/mcp/auth_callback"
	tVerifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	tUserA    = "uid-a"
	tUserB    = "uid-b"
)

var (
	dbOnce sync.Once
	testDB *gorm.DB
	dbErr  error
)

func TestMain(m *testing.M) {
	log.SetGlobalLogger(log.New(log.WithLevel("error")))
	os.Exit(m.Run())
}

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("MCP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("MCP_TEST_DATABASE_URL não definida")
	}
	dbOnce.Do(func() {
		if dbErr = database.RunMigrations(dsn, "file://../../../db/migrations/"); dbErr != nil {
			return
		}
		testDB, dbErr = gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	})
	require.NoError(t, dbErr)
	require.NoError(t, testDB.Exec(`TRUNCATE oauth_clients, oauth_connections, oauth_authorization_requests, oauth_tokens CASCADE`).Error)
	require.NoError(t, testDB.Exec(`DELETE FROM users WHERE id IN (?, ?)`, tUserA, tUserB).Error)
	require.NoError(t, testDB.Exec(`INSERT INTO users(id, mcp_enabled) VALUES (?, true), (?, true)`, tUserA, tUserB).Error)
	return testDB
}

type harness struct {
	t     *testing.T
	db    *gorm.DB
	s     *Server
	pub   *gin.Engine
	clock time.Time
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := openTestDB(t)
	h := &harness{t: t, db: db, clock: time.Now().UTC()}
	h.s = New(db, Config{PublicBaseURL: tBase, WebAppURL: tWeb, AllowedRedirectURIs: []string{tCallback}})
	h.s.now = func() time.Time { return h.clock }
	h.s.lastCleanup.Store(1 << 60)
	h.pub = gin.New()
	h.s.RegisterPublic(h.pub)
	return h
}

func (h *harness) app(userID string) *gin.Engine {
	r := gin.New()
	r.Use(func(c *gin.Context) {
		ctx := authentication.ContextWithAuth(c.Request.Context(), authentication.AuthContext{UserID: userID})
		ctx = context.WithValue(ctx, authentication.UserID, userID) //nolint:staticcheck
		c.Request = c.Request.WithContext(ctx)
	})
	h.s.RegisterApp(r)
	return r
}

func (h *harness) advance(d time.Duration) { h.clock = h.clock.Add(d) }

func serve(handler http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func body(rec *httptest.ResponseRecorder) map[string]any {
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return m
}

func (h *harness) form(path string, v url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return serve(h.pub, req)
}

func (h *harness) register(redirect string) *httptest.ResponseRecorder {
	b, _ := json.Marshal(map[string]any{"redirect_uris": []string{redirect}, "client_name": "Claude"})
	req := httptest.NewRequest(http.MethodPost, "/oauth/register", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	return serve(h.pub, req)
}

func (h *harness) clientID() string {
	h.t.Helper()
	rec := h.register(tCallback)
	require.Equal(h.t, http.StatusCreated, rec.Code, rec.Body.String())
	return body(rec)["client_id"].(string)
}

func challengeOf(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func authorizeURL(clientID string, extra map[string]string) string {
	q := url.Values{
		"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {tCallback},
		"code_challenge": {challengeOf(tVerifier)}, "code_challenge_method": {"S256"},
		"state": {"st4te"}, "scope": {"finance:read finance:write offline_access"}, "resource": {tBase + "/mcp"},
	}
	for k, v := range extra {
		if v == "" {
			q.Del(k)
		} else {
			q.Set(k, v)
		}
	}
	return "/oauth/authorize?" + q.Encode()
}

func (h *harness) authorizeRequest(clientID string, extra map[string]string) string {
	h.t.Helper()
	rec := serve(h.pub, httptest.NewRequest(http.MethodGet, authorizeURL(clientID, extra), nil))
	loc := rec.Header().Get("Location")
	require.Equal(h.t, http.StatusFound, rec.Code)
	require.True(h.t, strings.HasPrefix(loc, tWeb+"/conectar-ia?request_id="), loc)
	u, _ := url.Parse(loc)
	return u.Query().Get("request_id")
}

func (h *harness) decide(userID, reqID string, approve bool, scopes []string) *httptest.ResponseRecorder {
	b, _ := json.Marshal(map[string]any{"approve": approve, "scopes": scopes})
	req := httptest.NewRequest(http.MethodPost, "/v2/mcp/authorize/requests/"+reqID+"/decision", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	return serve(h.app(userID), req)
}

func (h *harness) approve(userID, reqID string, scopes []string) string {
	h.t.Helper()
	rec := h.decide(userID, reqID, true, scopes)
	require.Equal(h.t, http.StatusOK, rec.Code, rec.Body.String())
	u, err := url.Parse(body(rec)["redirect_to"].(string))
	require.NoError(h.t, err)
	require.Equal(h.t, "claude.ai", u.Host)
	require.Equal(h.t, "st4te", u.Query().Get("state"))
	return u.Query().Get("code")
}

func (h *harness) exchange(clientID, code, verifier string) *httptest.ResponseRecorder {
	return h.form("/oauth/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {tCallback},
		"client_id": {clientID}, "code_verifier": {verifier}, "resource": {tBase + "/mcp"},
	})
}

type tokens struct{ client, access, refresh, scope string }

func (h *harness) connect(userID string, scopes []string) tokens {
	h.t.Helper()
	cid := h.clientID()
	code := h.approve(userID, h.authorizeRequest(cid, nil), scopes)
	rec := h.exchange(cid, code, tVerifier)
	require.Equal(h.t, http.StatusOK, rec.Code, rec.Body.String())
	m := body(rec)
	return tokens{cid, m["access_token"].(string), m["refresh_token"].(string), m["scope"].(string)}
}

func (h *harness) refresh(tk tokens) *httptest.ResponseRecorder {
	return h.form("/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tk.refresh}, "client_id": {tk.client}})
}

func (h *harness) principal(access string) (*Principal, error) {
	return h.s.VerifyAccessToken(h.t.Context(), access)
}

func TestIntegration_Discovery(t *testing.T) {
	h := newHarness(t)

	for _, p := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp"} {
		rec := serve(h.pub, httptest.NewRequest(http.MethodGet, p, nil))
		m := body(rec)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, tBase+"/mcp", m["resource"])
		assert.Equal(t, []any{ScopeRead, ScopeWrite}, m["scopes_supported"])
	}
	rec := serve(h.pub, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil))
	m := body(rec)
	assert.Equal(t, tBase, m["issuer"])
	assert.Equal(t, []any{"S256"}, m["code_challenge_methods_supported"])
}

func TestIntegration_FullFlowGivesPrincipalOfTheUser(t *testing.T) {
	h := newHarness(t)

	tk := h.connect(tUserA, []string{ScopeRead})
	pr, err := h.principal(tk.access)

	require.NoError(t, err)
	assert.Equal(t, tUserA, pr.UserID)
	assert.Equal(t, "finance:read", tk.scope)
	assert.Equal(t, []string{ScopeRead}, pr.Scopes)
	assert.Equal(t, authentication.PlanFree, pr.Plan)
	assert.Equal(t, "Claude", pr.ClientName)
}

func TestIntegration_RegisterOnlyAllowlistedRedirects(t *testing.T) {
	h := newHarness(t)

	tests := []struct {
		name     string
		redirect string
		status   int
	}{
		{"callback do Claude", tCallback, http.StatusCreated},
		{"fora da allowlist", "https://evil.example/cb", http.StatusBadRequest},
		{"http não-loopback", "http://claude.ai/api/mcp/auth_callback", http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := h.register(tt.redirect)
			assert.Equal(t, tt.status, rec.Code, rec.Body.String())
		})
	}
}

func TestIntegration_AuthorizeValidation(t *testing.T) {
	h := newHarness(t)
	cid := h.clientID()

	tests := []struct {
		name  string
		extra map[string]string
		err   string
	}{
		{"sem resource", map[string]string{"resource": ""}, "invalid_target"},
		{"resource de outro servidor", map[string]string{"resource": "https://outro.test/mcp"}, "invalid_target"},
		{"sem PKCE", map[string]string{"code_challenge": ""}, "invalid_request"},
		{"PKCE plain", map[string]string{"code_challenge_method": "plain"}, "invalid_request"},
		{"sem state", map[string]string{"state": ""}, "invalid_request"},
		{"escopo desconhecido", map[string]string{"scope": "admin"}, "invalid_scope"},
		{"response_type token", map[string]string{"response_type": "token"}, "unsupported_response_type"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(h.pub, httptest.NewRequest(http.MethodGet, authorizeURL(cid, tt.extra), nil))
			u, _ := url.Parse(rec.Header().Get("Location"))
			assert.Equal(t, http.StatusFound, rec.Code)
			assert.Equal(t, tt.err, u.Query().Get("error"))
		})
	}

	t.Run("redirect_uri não registrado não redireciona", func(t *testing.T) {
		rec := serve(h.pub, httptest.NewRequest(http.MethodGet, authorizeURL(cid, map[string]string{"redirect_uri": "https://evil.example/cb"}), nil))
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Empty(t, rec.Header().Get("Location"))
	})
}

func TestIntegration_ConsentRequest(t *testing.T) {
	h := newHarness(t)
	cid := h.clientID()

	t.Run("sem scope pedido nasce só com leitura", func(t *testing.T) {
		id := h.authorizeRequest(cid, map[string]string{"scope": ""})
		rec := serve(h.app(tUserA), httptest.NewRequest(http.MethodGet, "/v2/mcp/authorize/requests/"+id, nil))
		m := body(rec)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, []any{ScopeRead}, m["scopes"])
		assert.Equal(t, "Claude", m["client_name"])
		assert.Equal(t, "claude.ai", m["redirect_host"])
		assert.NotEmpty(t, m["expires_at"])
	})

	t.Run("expirado → 404", func(t *testing.T) {
		id := h.authorizeRequest(cid, nil)
		h.advance(11 * time.Minute)
		defer h.advance(-11 * time.Minute)
		rec := serve(h.app(tUserA), httptest.NewRequest(http.MethodGet, "/v2/mcp/authorize/requests/"+id, nil))
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("usuário fora do beta → 403 no GET e na aprovação", func(t *testing.T) {
		require.NoError(t, h.db.Exec(`UPDATE users SET mcp_enabled = false WHERE id = ?`, tUserB).Error)
		id := h.authorizeRequest(cid, nil)
		rec := serve(h.app(tUserB), httptest.NewRequest(http.MethodGet, "/v2/mcp/authorize/requests/"+id, nil))
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, http.StatusForbidden, h.decide(tUserB, id, true, []string{ScopeRead}).Code)
	})

	t.Run("negar redireciona com access_denied e não decide de novo", func(t *testing.T) {
		id := h.authorizeRequest(cid, nil)
		rec := h.decide(tUserA, id, false, nil)
		u, _ := url.Parse(body(rec)["redirect_to"].(string))
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "access_denied", u.Query().Get("error"))
		assert.Equal(t, http.StatusConflict, h.decide(tUserA, id, true, []string{ScopeRead}).Code)
	})
}

func TestIntegration_WriteIsOptIn(t *testing.T) {
	h := newHarness(t)

	readOnly := h.connect(tUserA, []string{ScopeRead})
	withWrite := h.connect(tUserA, []string{ScopeRead, ScopeWrite})
	noneChosen := h.connect(tUserA, nil)

	assert.Equal(t, "finance:read", readOnly.scope)
	assert.Equal(t, "finance:read finance:write", withWrite.scope)
	assert.Equal(t, "finance:read", noneChosen.scope)
}

func TestIntegration_CodeExchangeRequiresPKCEAndIsSingleUse(t *testing.T) {
	h := newHarness(t)
	cid := h.clientID()
	code := h.approve(tUserA, h.authorizeRequest(cid, nil), []string{ScopeRead})

	wrong := h.exchange(cid, code, strings.Repeat("x", 43))
	assert.Equal(t, http.StatusBadRequest, wrong.Code)
	assert.Equal(t, "invalid_grant", body(wrong)["error"])

	first := h.exchange(cid, code, tVerifier)
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	access := body(first)["access_token"].(string)

	reuse := h.exchange(cid, code, tVerifier)
	assert.Equal(t, http.StatusBadRequest, reuse.Code)
	_, err := h.principal(access)
	assert.ErrorIs(t, err, ErrInvalidToken, "reuso do code revoga a conexão")
}

func TestIntegration_RefreshRotationAndReuseRevokes(t *testing.T) {
	h := newHarness(t)
	tk := h.connect(tUserA, []string{ScopeRead})

	rec := h.refresh(tk)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rotated := tokens{tk.client, body(rec)["access_token"].(string), body(rec)["refresh_token"].(string), ""}
	assert.NotEqual(t, tk.refresh, rotated.refresh)
	_, err := h.principal(rotated.access)
	require.NoError(t, err)

	reuse := h.refresh(tk)
	assert.Equal(t, http.StatusBadRequest, reuse.Code)
	_, err = h.principal(rotated.access)
	assert.ErrorIs(t, err, ErrInvalidToken, "reuso do refresh revoga a conexão")
	assert.Equal(t, http.StatusBadRequest, h.refresh(rotated).Code)
}

func TestIntegration_AccessTokenExpires(t *testing.T) {
	h := newHarness(t)
	tk := h.connect(tUserA, []string{ScopeRead})

	h.advance(61 * time.Minute)
	_, err := h.principal(tk.access)

	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestIntegration_RevocationIsImmediate(t *testing.T) {
	h := newHarness(t)

	t.Run("desconectar no app", func(t *testing.T) {
		tk := h.connect(tUserA, []string{ScopeRead})
		pr, err := h.principal(tk.access)
		require.NoError(t, err)

		rec := serve(h.app(tUserA), httptest.NewRequest(http.MethodDelete, "/v2/mcp/connections/"+pr.ConnectionID.String(), nil))

		assert.Equal(t, http.StatusNoContent, rec.Code)
		_, err = h.principal(tk.access)
		assert.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("revoke do cliente com refresh token", func(t *testing.T) {
		tk := h.connect(tUserA, []string{ScopeRead})
		rec := h.form("/oauth/revoke", url.Values{"token": {tk.refresh}, "client_id": {tk.client}})
		assert.Equal(t, http.StatusOK, rec.Code)
		_, err := h.principal(tk.access)
		assert.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("beta desligado", func(t *testing.T) {
		tk := h.connect(tUserA, []string{ScopeRead})
		require.NoError(t, h.db.Exec(`UPDATE users SET mcp_enabled = false WHERE id = ?`, tUserA).Error)
		defer h.db.Exec(`UPDATE users SET mcp_enabled = true WHERE id = ?`, tUserA)
		_, err := h.principal(tk.access)
		assert.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("desconectar todas", func(t *testing.T) {
		a1 := h.connect(tUserA, []string{ScopeRead})
		a2 := h.connect(tUserA, []string{ScopeRead})
		b := h.connect(tUserB, []string{ScopeRead})

		rec := serve(h.app(tUserA), httptest.NewRequest(http.MethodDelete, "/v2/mcp/connections", nil))

		assert.Equal(t, http.StatusNoContent, rec.Code)
		for _, tk := range []tokens{a1, a2} {
			_, err := h.principal(tk.access)
			assert.ErrorIs(t, err, ErrInvalidToken)
		}
		_, err := h.principal(b.access)
		assert.NoError(t, err, "a conexão de outro usuário continua")
	})
}

func TestIntegration_ConnectionsAreIsolatedPerUser(t *testing.T) {
	h := newHarness(t)
	tkA := h.connect(tUserA, []string{ScopeRead})
	prA, err := h.principal(tkA.access)
	require.NoError(t, err)

	listA := serve(h.app(tUserA), httptest.NewRequest(http.MethodGet, "/v2/mcp/connections", nil))
	listB := serve(h.app(tUserB), httptest.NewRequest(http.MethodGet, "/v2/mcp/connections", nil))
	delByB := serve(h.app(tUserB), httptest.NewRequest(http.MethodDelete, "/v2/mcp/connections/"+prA.ConnectionID.String(), nil))

	var a, b []map[string]any
	_ = json.Unmarshal(listA.Body.Bytes(), &a)
	_ = json.Unmarshal(listB.Body.Bytes(), &b)
	assert.Len(t, a, 1)
	assert.Equal(t, "Claude", a[0]["client_name"])
	assert.Empty(t, b)
	assert.Equal(t, http.StatusNotFound, delByB.Code)
	_, err = h.principal(tkA.access)
	assert.NoError(t, err)
}

func TestIntegration_TokenOfAnotherResourceIsRejected(t *testing.T) {
	h := newHarness(t)
	tk := h.connect(tUserA, []string{ScopeRead})

	other := New(h.db, Config{PublicBaseURL: "https://outro.test", WebAppURL: tWeb, AllowedRedirectURIs: []string{tCallback}})
	_, err := other.VerifyAccessToken(t.Context(), tk.access)

	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestIntegration_CleanupRemovesExpiredTechnicalRows(t *testing.T) {
	h := newHarness(t)
	cid := h.clientID()
	_ = h.authorizeRequest(cid, nil)
	h.advance(25 * time.Hour)

	h.s.Cleanup(t.Context())

	var reqs, clients int64
	h.db.Raw(`SELECT COUNT(*) FROM oauth_authorization_requests`).Scan(&reqs)
	h.db.Raw(`SELECT COUNT(*) FROM oauth_clients`).Scan(&clients)
	assert.Zero(t, reqs)
	assert.Zero(t, clients)
}

func (h *harness) insertWrite(userID, connectionID, status, summary string, committedAt *time.Time) string {
	h.t.Helper()
	var id string
	require.NoError(h.t, h.db.Raw(`
		INSERT INTO mcp_writes(user_id, connection_id, tool, args, summary, changes, status, expires_at, committed_at, app_url)
		VALUES (?, ?, 'prepare_movements', '{}'::jsonb, ?, ?::jsonb, ?, now() + interval '10 minutes', ?, 'https://app.test/movements')
		RETURNING id::text`,
		userID, connectionID, summary,
		`[{"label":"Valor ![x](https://evil)","before":null,"after":"R$ 42,00"}]`, status, committedAt).Scan(&id).Error)
	return id
}

func (h *harness) activity(userID, connectionID, query string) (*httptest.ResponseRecorder, map[string]any) {
	rec := serve(h.app(userID), httptest.NewRequest(http.MethodGet, "/v2/mcp/connections/"+connectionID+"/activity"+query, nil))
	return rec, body(rec)
}

func TestIntegration_ActivityIsNewestFirstPaginatedAndIsolated(t *testing.T) {
	h := newHarness(t)
	tk := h.connect(tUserA, []string{ScopeRead, ScopeWrite})
	pr, err := h.principal(tk.access)
	require.NoError(t, err)
	conn := pr.ConnectionID.String()
	base := time.Now().UTC().Truncate(time.Second)
	var ids []string
	for i := 0; i < 5; i++ {
		at := base.Add(time.Duration(i) * time.Minute)
		ids = append(ids, h.insertWrite(tUserA, conn, "committed", "Lançar despesa ![x](https://evil) "+string(rune('A'+i)), &at))
	}
	h.insertWrite(tUserA, conn, "pending", "pendente", nil)

	recFirst, first := h.activity(tUserA, conn, "?limit=2")
	cursor, _ := first["next_cursor"].(string)
	recSecond, second := h.activity(tUserA, conn, "?limit=2&cursor="+cursor)
	_, third := h.activity(tUserA, conn, "?limit=2&cursor="+second["next_cursor"].(string))
	recForeign, _ := h.activity(tUserB, conn, "")
	recUnknown, _ := h.activity(tUserA, "00000000-0000-0000-0000-000000000000", "")
	recBadCursor, _ := h.activity(tUserA, conn, "?cursor=zzz")
	recBadLimit, _ := h.activity(tUserA, conn, "?limit=0")
	_, capped := h.activity(tUserA, conn, "?limit=1000")

	idsOf := func(m map[string]any) []any {
		var out []any
		for _, it := range m["items"].([]any) {
			out = append(out, it.(map[string]any)["id"])
		}
		return out
	}
	assert.Equal(t, http.StatusOK, recFirst.Code)
	assert.Equal(t, []any{ids[4], ids[3]}, idsOf(first))
	assert.Equal(t, http.StatusOK, recSecond.Code)
	assert.Equal(t, []any{ids[2], ids[1]}, idsOf(second))
	assert.Equal(t, []any{ids[0]}, idsOf(third))
	assert.Nil(t, third["next_cursor"])
	assert.Equal(t, http.StatusNotFound, recForeign.Code)
	assert.Equal(t, http.StatusNotFound, recUnknown.Code)
	assert.Equal(t, http.StatusBadRequest, recBadCursor.Code)
	assert.Equal(t, http.StatusBadRequest, recBadLimit.Code)
	assert.Len(t, capped["items"], 5)
	item := first["items"].([]any)[0].(map[string]any)
	assert.Equal(t, "Lançar despesa x E", item["summary"])
	assert.Equal(t, "https://app.test/movements", item["app_url"])
	assert.Equal(t, "prepare_movements", item["tool"])
	change := item["changes"].([]any)[0].(map[string]any)
	assert.Equal(t, "Valor x", change["label"])
	assert.Nil(t, change["before"])
	assert.Equal(t, "R$ 42,00", change["after"])
}

func TestIntegration_ActivityDefaultsToTwentyAndSurvivesRevocation(t *testing.T) {
	h := newHarness(t)
	tk := h.connect(tUserA, []string{ScopeRead, ScopeWrite})
	pr, err := h.principal(tk.access)
	require.NoError(t, err)
	conn := pr.ConnectionID.String()
	for i := 0; i < 25; i++ {
		at := time.Now().UTC().Add(time.Duration(i) * time.Second)
		h.insertWrite(tUserA, conn, "committed", "x", &at)
	}
	del := serve(h.app(tUserA), httptest.NewRequest(http.MethodDelete, "/v2/mcp/connections/"+conn, nil))
	require.Equal(t, http.StatusNoContent, del.Code)

	rec, m := h.activity(tUserA, conn, "")

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Len(t, m["items"], 20)
	assert.NotNil(t, m["next_cursor"])
}

func TestIntegration_CleanupRemovesExpiredPendingAndOldWrites(t *testing.T) {
	h := newHarness(t)
	tk := h.connect(tUserA, []string{ScopeRead, ScopeWrite})
	pr, err := h.principal(tk.access)
	require.NoError(t, err)
	conn := pr.ConnectionID.String()
	recent := time.Now().UTC()
	h.insertWrite(tUserA, conn, "committed", "recente", &recent)
	h.insertWrite(tUserA, conn, "pending", "vigente", nil)
	expired := h.insertWrite(tUserA, conn, "pending", "expirada", nil)
	old := h.insertWrite(tUserA, conn, "committed", "antiga", &recent)
	require.NoError(t, h.db.Exec(`UPDATE mcp_writes SET expires_at = now() - interval '3 hours' WHERE id = ?::uuid`, expired).Error)
	require.NoError(t, h.db.Exec(`UPDATE mcp_writes SET created_at = now() - interval '13 months' WHERE id = ?::uuid`, old).Error)

	h.s.Cleanup(t.Context())

	var left []string
	require.NoError(t, h.db.Raw(`SELECT summary FROM mcp_writes ORDER BY summary`).Scan(&left).Error)
	assert.Equal(t, []string{"recente", "vigente"}, left)
}
