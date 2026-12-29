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
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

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
	require.NoError(t, testDB.Exec(`INSERT INTO users(id) VALUES (?), (?)`, tUserA, tUserB).Error)
	return testDB
}

type harness struct {
	t        *testing.T
	db       *gorm.DB
	s        *Server
	pub      *gin.Engine
	clock    time.Time
	loginAge time.Duration
	notifier *fakeNotifier
}

type notification struct {
	userID, clientName string
	connectionID       uuid.UUID
}

type fakeNotifier struct {
	mu   sync.Mutex
	sent []notification
	err  error
}

func (f *fakeNotifier) ConnectionCreated(_ context.Context, userID, clientName string, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, notification{userID, clientName, id})
	return f.err
}

func (f *fakeNotifier) snapshot() []notification {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.sent)
}

func (f *fakeNotifier) reset(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent, f.err = nil, err
}

func (h *harness) waitNotifications(n int) []notification {
	h.t.Helper()
	require.Eventually(h.t, func() bool { return len(h.notifier.snapshot()) >= n }, 2*time.Second, 10*time.Millisecond)
	return h.notifier.snapshot()
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := openTestDB(t)
	h := &harness{t: t, db: db, clock: time.Now().UTC(), loginAge: time.Minute, notifier: &fakeNotifier{}}
	h.s = New(db, Config{PublicBaseURL: tBase, WebAppURL: tWeb, AllowedRedirectURIs: []string{tCallback}}).WithNotifier(h.notifier)
	h.s.now = func() time.Time { return h.clock }
	h.s.lastCleanup.Store(1 << 60)
	h.pub = gin.New()
	h.s.RegisterPublic(h.pub)
	return h
}

func (h *harness) app(userID string) *gin.Engine {
	r := gin.New()
	r.Use(func(c *gin.Context) {
		ctx := authentication.ContextWithAuth(c.Request.Context(),
			authentication.AuthContext{UserID: userID, AuthTime: h.clock.Add(-h.loginAge)})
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

func (h *harness) register(redirects ...string) *httptest.ResponseRecorder {
	b, _ := json.Marshal(map[string]any{"redirect_uris": redirects, "client_name": "Claude"})
	req := httptest.NewRequest(http.MethodPost, "/oauth/register", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	return serve(h.pub, req)
}

func (h *harness) clientID() string {
	h.t.Helper()
	return h.clientIDFor(tCallback)
}

func (h *harness) clientIDFor(redirects ...string) string {
	h.t.Helper()
	rec := h.register(redirects...)
	require.Equal(h.t, http.StatusCreated, rec.Code, rec.Body.String())
	return body(rec)["client_id"].(string)
}

func challengeOf(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func splitQuery(t *testing.T, raw string) (string, url.Values) {
	t.Helper()
	u, err := url.Parse(raw)
	require.NoError(t, err)
	q := u.Query()
	u.RawQuery = ""
	return u.String(), q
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
	type (
		input struct {
			extra map[string]string
		}
		expected struct {
			status   int
			location string
			err      string
			state    string
			iss      []string
			tenant   string
		}
	)

	const callbackWithQuery = tCallback + "?tenant=1"

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should return invalid_target when resource is missing": {
			input:    input{extra: map[string]string{"resource": ""}},
			expected: expected{status: http.StatusFound, location: tCallback, err: "invalid_target", state: "st4te", iss: []string{tBase}},
		},
		"should return invalid_target when resource belongs to another server": {
			input:    input{extra: map[string]string{"resource": "https://outro.test/mcp"}},
			expected: expected{status: http.StatusFound, location: tCallback, err: "invalid_target", state: "st4te", iss: []string{tBase}},
		},
		"should return invalid_request when PKCE is missing": {
			input:    input{extra: map[string]string{"code_challenge": ""}},
			expected: expected{status: http.StatusFound, location: tCallback, err: "invalid_request", state: "st4te", iss: []string{tBase}},
		},
		"should return invalid_request when PKCE method is plain": {
			input:    input{extra: map[string]string{"code_challenge_method": "plain"}},
			expected: expected{status: http.StatusFound, location: tCallback, err: "invalid_request", state: "st4te", iss: []string{tBase}},
		},
		"should return invalid_request when state is missing": {
			input:    input{extra: map[string]string{"state": ""}},
			expected: expected{status: http.StatusFound, location: tCallback, err: "invalid_request", iss: []string{tBase}},
		},
		"should return invalid_scope when scope is unknown": {
			input:    input{extra: map[string]string{"scope": "admin"}},
			expected: expected{status: http.StatusFound, location: tCallback, err: "invalid_scope", state: "st4te", iss: []string{tBase}},
		},
		"should return unsupported_response_type when response_type is token": {
			input:    input{extra: map[string]string{"response_type": "token"}},
			expected: expected{status: http.StatusFound, location: tCallback, err: "unsupported_response_type", state: "st4te", iss: []string{tBase}},
		},
		"should return server_error when the request cannot be stored": {
			// O Postgres não aceita NUL em TEXT, então o INSERT falha.
			input:    input{extra: map[string]string{"state": "a\x00b"}},
			expected: expected{status: http.StatusFound, location: tCallback, err: "server_error", state: "a\x00b", iss: []string{tBase}},
		},
		"should keep the redirect_uri query when it already has one": {
			input:    input{extra: map[string]string{"redirect_uri": callbackWithQuery, "scope": "admin"}},
			expected: expected{status: http.StatusFound, location: tCallback, err: "invalid_scope", state: "st4te", iss: []string{tBase}, tenant: "1"},
		},
		"should not send iss when redirecting to the web app": {
			input:    input{},
			expected: expected{status: http.StatusFound, location: tWeb + "/conectar-ia"},
		},
		"should not redirect when redirect_uri is not registered": {
			input:    input{extra: map[string]string{"redirect_uri": "https://evil.example/cb"}},
			expected: expected{status: http.StatusBadRequest},
		},
	}

	h := newHarness(t)
	h.s.cfg.AllowedRedirectURIs = []string{tCallback, callbackWithQuery}
	cid := h.clientIDFor(tCallback, callbackWithQuery)

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Act
			rec := serve(h.pub, httptest.NewRequest(http.MethodGet, authorizeURL(cid, tc.input.extra), nil))

			// Assert
			location, query := splitQuery(t, rec.Header().Get("Location"))
			assert.Equal(t, tc.expected.status, rec.Code)
			assert.Equal(t, tc.expected.location, location)
			assert.Equal(t, tc.expected.err, query.Get("error"))
			assert.Equal(t, tc.expected.state, query.Get("state"))
			assert.Equal(t, tc.expected.iss, query["iss"])
			assert.Equal(t, tc.expected.tenant, query.Get("tenant"))
		})
	}
}

func TestIntegration_DecisionIdentifiesIssuer(t *testing.T) {
	type (
		input struct {
			redirectURI string
			approve     bool
		}
		expected struct {
			err     string
			hasCode bool
			tenant  string
		}
	)

	const callbackWithQuery = tCallback + "?tenant=1"

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should return iss with the code when approved": {
			input:    input{redirectURI: tCallback, approve: true},
			expected: expected{hasCode: true},
		},
		"should return iss with access_denied when denied": {
			input:    input{redirectURI: tCallback},
			expected: expected{err: "access_denied"},
		},
		"should keep the redirect_uri query when approved": {
			input:    input{redirectURI: callbackWithQuery, approve: true},
			expected: expected{hasCode: true, tenant: "1"},
		},
		"should keep the redirect_uri query when denied": {
			input:    input{redirectURI: callbackWithQuery},
			expected: expected{err: "access_denied", tenant: "1"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			h := newHarness(t)
			h.s.cfg.AllowedRedirectURIs = []string{tCallback, callbackWithQuery}
			cid := h.clientIDFor(tCallback, callbackWithQuery)
			reqID := h.authorizeRequest(cid, map[string]string{"redirect_uri": tc.input.redirectURI})
			// A api normal atende a decisão sem a config do servidor MCP.
			h.s.cfg = Config{}

			// Act
			rec := h.decide(tUserA, reqID, tc.input.approve, []string{ScopeRead})

			// Assert
			redirectTo, _ := body(rec)["redirect_to"].(string)
			location, query := splitQuery(t, redirectTo)
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, tCallback, location)
			assert.Equal(t, []string{tBase}, query["iss"])
			assert.Equal(t, "st4te", query.Get("state"))
			assert.Equal(t, tc.expected.err, query.Get("error"))
			assert.Equal(t, tc.expected.hasCode, query.Has("code"))
			assert.Equal(t, tc.expected.tenant, query.Get("tenant"))
		})
	}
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

	t.Run("usuário que nunca teve o beta vê o pedido e aprova", func(t *testing.T) {
		id := h.authorizeRequest(cid, nil)
		rec := serve(h.app(tUserB), httptest.NewRequest(http.MethodGet, "/v2/mcp/authorize/requests/"+id, nil))
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, http.StatusOK, h.decide(tUserB, id, true, []string{ScopeRead}).Code)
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

	h.advance(refreshReuseTolerance + time.Second)
	reuse := h.refresh(tk)
	assert.Equal(t, http.StatusBadRequest, reuse.Code)
	assert.Equal(t, "invalid_grant", body(reuse)["error"])
	_, err = h.principal(rotated.access)
	assert.ErrorIs(t, err, ErrInvalidToken, "reuso do refresh depois de 30 s revoga a conexão")
	assert.Equal(t, http.StatusBadRequest, h.refresh(rotated).Code)
}

func TestIntegration_RefreshReuseWithinToleranceIssuesANewPair(t *testing.T) {
	h := newHarness(t)
	tk := h.connect(tUserA, []string{ScopeRead, ScopeWrite})

	first := h.refresh(tk)
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	h.advance(refreshReuseTolerance - time.Second)
	second := h.refresh(tk)

	require.Equal(t, http.StatusOK, second.Code, second.Body.String())
	a := tokens{tk.client, body(first)["access_token"].(string), body(first)["refresh_token"].(string), ""}
	b := tokens{tk.client, body(second)["access_token"].(string), body(second)["refresh_token"].(string), body(second)["scope"].(string)}
	assert.NotEqual(t, a.refresh, b.refresh)
	assert.NotEqual(t, a.access, b.access)
	assert.Equal(t, "finance:read finance:write", b.scope)
	for _, access := range []string{a.access, b.access} {
		_, err := h.principal(access)
		assert.NoError(t, err, "nada é revogado dentro da tolerância")
	}
	assert.Equal(t, http.StatusOK, h.refresh(b).Code)
}

func TestIntegration_RefreshToleranceDoesNotSlide(t *testing.T) {
	h := newHarness(t)
	tk := h.connect(tUserA, []string{ScopeRead})
	require.Equal(t, http.StatusOK, h.refresh(tk).Code)

	h.advance(20 * time.Second)
	require.Equal(t, http.StatusOK, h.refresh(tk).Code)
	h.advance(11 * time.Second)
	late := h.refresh(tk)

	assert.Equal(t, http.StatusBadRequest, late.Code)
	assert.Equal(t, "invalid_grant", body(late)["error"])
}

func TestIntegration_CodeReuseRevokesEvenWithinTolerance(t *testing.T) {
	h := newHarness(t)
	cid := h.clientID()
	code := h.approve(tUserA, h.authorizeRequest(cid, nil), []string{ScopeRead})
	first := h.exchange(cid, code, tVerifier)
	require.Equal(t, http.StatusOK, first.Code)

	reuse := h.exchange(cid, code, tVerifier)

	assert.Equal(t, http.StatusBadRequest, reuse.Code)
	_, err := h.principal(body(first)["access_token"].(string))
	assert.ErrorIs(t, err, ErrInvalidToken)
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

	t.Run("usuário que nunca teve o beta recebe token válido", func(t *testing.T) {
		tk := h.connect(tUserA, []string{ScopeRead})
		pr, err := h.principal(tk.access)
		require.NoError(t, err)
		assert.Equal(t, tUserA, pr.UserID)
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

func TestIntegration_CleanupRemovesConnectionsRevokedOverTwelveMonthsAgo(t *testing.T) {
	h := newHarness(t)
	now := h.clock
	old := h.connectNamed(tUserA, "Velha")
	oldWithOldWrite := h.connectNamed(tUserA, "Velha com escrita antiga")
	oldWithRecentWrite := h.connectNamed(tUserA, "Velha com escrita recente")
	recent := h.connectNamed(tUserA, "Recente")
	active := h.connectNamed(tUserA, "Ativa")
	for _, id := range []uuid.UUID{old, oldWithOldWrite, oldWithRecentWrite} {
		h.revokeAt(id, now.AddDate(0, -13, 0))
	}
	h.revokeAt(recent, now.AddDate(0, -11, 0))
	oldWrite := h.insertWrite(tUserA, oldWithOldWrite.String(), "committed", "antiga", &now)
	recentWrite := h.insertWrite(tUserA, oldWithRecentWrite.String(), "committed", "recente", &now)
	require.NoError(t, h.db.Exec(`UPDATE mcp_writes SET created_at = ? WHERE id = ?::uuid`, now.AddDate(0, -14, 0), oldWrite).Error)
	require.NoError(t, h.db.Exec(`UPDATE mcp_writes SET created_at = ? WHERE id = ?::uuid`, now.AddDate(0, -11, 0), recentWrite).Error)

	h.s.Cleanup(t.Context())

	var left []uuid.UUID
	require.NoError(t, h.db.Raw(`SELECT id FROM oauth_connections WHERE user_id = ?`, tUserA).Scan(&left).Error)
	assert.ElementsMatch(t, []uuid.UUID{oldWithRecentWrite, recent, active}, left)
	var orphanTokens int64
	require.NoError(t, h.db.Raw(`SELECT COUNT(*) FROM oauth_tokens WHERE connection_id IN (?, ?)`, old, oldWithOldWrite).Scan(&orphanTokens).Error)
	assert.Zero(t, orphanTokens)
	var writes []string
	require.NoError(t, h.db.Raw(`SELECT summary FROM mcp_writes ORDER BY summary`).Scan(&writes).Error)
	assert.Equal(t, []string{"recente"}, writes)
}

func (h *harness) decideWithLoginAge(userID, reqID string, approve bool, age time.Duration) *httptest.ResponseRecorder {
	previous := h.loginAge
	h.loginAge = age
	defer func() { h.loginAge = previous }()
	return h.decide(userID, reqID, approve, []string{ScopeRead})
}

func TestIntegration_ApproveRequiresRecentLogin(t *testing.T) {
	h := newHarness(t)
	cid := h.clientID()

	tests := map[string]struct {
		age     time.Duration
		approve bool
		status  int
		errBody any
	}{
		"login há 1 minuto aprova":                      {age: time.Minute, approve: true, status: http.StatusOK},
		"login há exatamente 5 minutos aprova":          {age: 5 * time.Minute, approve: true, status: http.StatusOK},
		"login há mais de 5 minutos exige reautenticar": {age: 5*time.Minute + time.Second, approve: true, status: http.StatusUnauthorized, errBody: "reauth_required"},
		"login antigo ainda pode negar":                 {age: 24 * time.Hour, approve: false, status: http.StatusOK},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			id := h.authorizeRequest(cid, nil)

			rec := h.decideWithLoginAge(tUserA, id, tt.approve, tt.age)

			assert.Equal(t, tt.status, rec.Code, rec.Body.String())
			assert.Equal(t, tt.errBody, body(rec)["error"])
		})
	}

	t.Run("pedido segue pendente e aprova depois de reautenticar", func(t *testing.T) {
		id := h.authorizeRequest(cid, nil)
		var connections int64

		stale := h.decideWithLoginAge(tUserA, id, true, time.Hour)
		require.NoError(t, h.db.Raw(`SELECT COUNT(*) FROM oauth_connections WHERE user_id = ?`, tUserA).Scan(&connections).Error)
		before := connections
		get := serve(h.app(tUserA), httptest.NewRequest(http.MethodGet, "/v2/mcp/authorize/requests/"+id, nil))
		fresh := h.decideWithLoginAge(tUserA, id, true, time.Second)

		assert.Equal(t, http.StatusUnauthorized, stale.Code)
		assert.Equal(t, http.StatusOK, get.Code)
		assert.Equal(t, http.StatusOK, fresh.Code)
		require.NoError(t, h.db.Raw(`SELECT COUNT(*) FROM oauth_connections WHERE user_id = ?`, tUserA).Scan(&connections).Error)
		assert.Equal(t, before+1, connections)
	})

	t.Run("sem auth_time no token exige reautenticar", func(t *testing.T) {
		id := h.authorizeRequest(cid, nil)
		r := gin.New()
		r.Use(func(c *gin.Context) {
			ctx := authentication.ContextWithAuth(c.Request.Context(), authentication.AuthContext{UserID: tUserA})
			c.Request = c.Request.WithContext(ctx)
		})
		h.s.RegisterApp(r)
		req := httptest.NewRequest(http.MethodPost, "/v2/mcp/authorize/requests/"+id+"/decision", strings.NewReader(`{"approve":true,"scopes":["finance:read"]}`))

		rec := serve(r, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, "reauth_required", body(rec)["error"])
	})

	t.Run("usuário que nunca teve o beta e login antigo recebe reauth", func(t *testing.T) {
		id := h.authorizeRequest(cid, nil)

		rec := h.decideWithLoginAge(tUserB, id, true, time.Hour)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, "reauth_required", body(rec)["error"])
	})
}

func TestIntegration_ApprovalSendsPushOfNewConnection(t *testing.T) {
	h := newHarness(t)
	cid := h.clientID()

	t.Run("aprovar avisa o usuário com a conexão criada", func(t *testing.T) {
		tk := h.connect(tUserA, []string{ScopeRead})
		pr, err := h.principal(tk.access)
		require.NoError(t, err)

		sent := h.waitNotifications(1)
		require.Len(t, sent, 1)
		assert.Equal(t, notification{tUserA, "Claude", pr.ConnectionID}, sent[0])
	})

	t.Run("negar e reautenticar pendente não avisam", func(t *testing.T) {
		h.notifier.reset(nil)
		denied := h.authorizeRequest(cid, nil)
		stale := h.authorizeRequest(cid, nil)

		h.decide(tUserA, denied, false, nil)
		h.decideWithLoginAge(tUserA, stale, true, time.Hour)

		time.Sleep(50 * time.Millisecond)
		assert.Empty(t, h.notifier.snapshot())
	})

	t.Run("falha no push não falha a decisão", func(t *testing.T) {
		h.notifier.reset(assert.AnError)
		defer h.notifier.reset(nil)

		code := h.approve(tUserA, h.authorizeRequest(cid, nil), []string{ScopeRead})

		assert.NotEmpty(t, code)
		assert.Equal(t, http.StatusOK, h.exchange(cid, code, tVerifier).Code)
	})
}

func (h *harness) connections(userID string) []map[string]any {
	h.t.Helper()
	rec := serve(h.app(userID), httptest.NewRequest(http.MethodGet, "/v2/mcp/connections", nil))
	require.Equal(h.t, http.StatusOK, rec.Code)
	var out []map[string]any
	require.NoError(h.t, json.Unmarshal(rec.Body.Bytes(), &out))
	return out
}

func (h *harness) connectNamed(userID, name string) uuid.UUID {
	h.t.Helper()
	tk := h.connect(userID, []string{ScopeRead, ScopeWrite})
	require.NoError(h.t, h.db.Exec(`UPDATE oauth_clients SET client_name = ? WHERE client_id = ?`, name, tk.client).Error)
	pr, err := h.principal(tk.access)
	require.NoError(h.t, err)
	return pr.ConnectionID
}

func (h *harness) revokeAt(id uuid.UUID, at time.Time) {
	h.t.Helper()
	require.NoError(h.t, h.db.Exec(`UPDATE oauth_connections SET revoked_at = ? WHERE id = ?`, at, id).Error)
}

func (h *harness) setLastUsed(id uuid.UUID, at *time.Time) {
	h.t.Helper()
	require.NoError(h.t, h.db.Exec(`UPDATE oauth_connections SET last_used_at = ? WHERE id = ?`, at, id).Error)
}

func namesOf(list []map[string]any) []any {
	out := make([]any, 0, len(list))
	for _, c := range list {
		out = append(out, c["client_name"])
	}
	return out
}

func TestIntegration_ConnectionsListIncludesDisconnectedWithActivity(t *testing.T) {
	h := newHarness(t)
	now := h.clock.Truncate(time.Second)
	recent, older := now.Add(-time.Hour), now.Add(-48*time.Hour)

	activeUnused := h.connectNamed(tUserA, "ativa sem uso")
	activeNew := h.connectNamed(tUserA, "ativa recente")
	activeOld := h.connectNamed(tUserA, "ativa antiga")
	revokedNoWrites := h.connectNamed(tUserA, "desconectada sem atividade")
	revokedRecent := h.connectNamed(tUserA, "desconectada recente")
	revokedOlder := h.connectNamed(tUserA, "desconectada antiga")
	revokedPending := h.connectNamed(tUserA, "desconectada só com prévia")
	revokedExpired := h.connectNamed(tUserA, "desconectada há mais de 12 meses")
	revokedBoundary := h.connectNamed(tUserA, "desconectada há 12 meses menos 1 dia")
	_ = activeUnused
	h.setLastUsed(activeNew, &recent)
	h.setLastUsed(activeOld, &older)
	h.setLastUsed(activeUnused, nil)

	for _, id := range []uuid.UUID{revokedRecent, revokedOlder, revokedExpired, revokedBoundary} {
		h.insertWrite(tUserA, id.String(), "committed", "x", &now)
	}
	h.insertWrite(tUserA, revokedPending.String(), "pending", "x", nil)
	h.revokeAt(revokedNoWrites, now.Add(-time.Hour))
	h.revokeAt(revokedRecent, now.Add(-time.Hour))
	h.revokeAt(revokedOlder, now.Add(-24*time.Hour))
	h.revokeAt(revokedPending, now.Add(-time.Hour))
	h.revokeAt(revokedExpired, now.AddDate(0, -12, -1))
	h.revokeAt(revokedBoundary, now.AddDate(0, -12, 1))

	list := h.connections(tUserA)

	assert.Equal(t, []any{
		"ativa recente", "ativa antiga", "ativa sem uso",
		"desconectada recente", "desconectada antiga", "desconectada há 12 meses menos 1 dia",
	}, namesOf(list))
	for _, c := range list[:3] {
		assert.Nil(t, c["revoked_at"], c["client_name"])
	}
	for _, c := range list[3:] {
		_, err := time.Parse(time.RFC3339, c["revoked_at"].(string))
		assert.NoError(t, err, c["client_name"])
	}
	assert.Equal(t, now.Add(-time.Hour).UTC().Format(time.RFC3339), list[3]["revoked_at"])
	assert.Empty(t, h.connections(tUserB))
}

func TestIntegration_DisconnectedConnectionKeepsActivityAndCannotBeRevokedAgain(t *testing.T) {
	h := newHarness(t)
	now := h.clock.Truncate(time.Second)
	id := h.connectNamed(tUserA, "IA")
	h.insertWrite(tUserA, id.String(), "committed", "gravou", &now)
	del := serve(h.app(tUserA), httptest.NewRequest(http.MethodDelete, "/v2/mcp/connections/"+id.String(), nil))
	require.Equal(t, http.StatusNoContent, del.Code)

	list := h.connections(tUserA)
	activityRec, activity := h.activity(tUserA, id.String(), "")
	again := serve(h.app(tUserA), httptest.NewRequest(http.MethodDelete, "/v2/mcp/connections/"+id.String(), nil))
	foreign, _ := h.activity(tUserB, id.String(), "")

	require.Len(t, list, 1)
	assert.Equal(t, id.String(), list[0]["id"])
	assert.NotNil(t, list[0]["revoked_at"])
	assert.Equal(t, http.StatusOK, activityRec.Code)
	assert.Len(t, activity["items"], 1)
	assert.Equal(t, http.StatusNotFound, again.Code)
	assert.Equal(t, http.StatusNotFound, foreign.Code)
}

func TestIntegration_DeleteAllRevokesOnlyActiveOnes(t *testing.T) {
	h := newHarness(t)
	now := h.clock.Truncate(time.Second)
	activeID := h.connectNamed(tUserA, "ativa")
	gone := h.connectNamed(tUserA, "desconectada")
	h.insertWrite(tUserA, gone.String(), "committed", "x", &now)
	h.revokeAt(gone, now.Add(-time.Hour))

	rec := serve(h.app(tUserA), httptest.NewRequest(http.MethodDelete, "/v2/mcp/connections", nil))
	list := h.connections(tUserA)

	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Equal(t, []any{"desconectada"}, namesOf(list))
	assert.Equal(t, now.Add(-time.Hour).UTC().Format(time.RFC3339), list[0]["revoked_at"])
	var revoked bool
	require.NoError(t, h.db.Raw(`SELECT revoked_at IS NOT NULL FROM oauth_connections WHERE id = ?`, activeID).Scan(&revoked).Error)
	assert.True(t, revoked)
}

func TestIntegration_RegisterSanitizesClientName(t *testing.T) {
	h := newHarness(t)

	tests := map[string]struct {
		name   string
		status int
		stored []string
		echoed any
	}{
		"texto comum":                   {name: "Claude", status: http.StatusCreated, stored: []string{"Claude"}, echoed: "Claude"},
		"bidi e zero-width":             {name: "Cla\u202eude\u200b", status: http.StatusCreated, stored: []string{"Claude"}, echoed: "Claude"},
		"unicode tags":                  {name: "Claude\U000E0041\U000E0042", status: http.StatusCreated, stored: []string{"Claude"}, echoed: "Claude"},
		"controle":                      {name: "Cla\x00ude\n", status: http.StatusCreated, stored: []string{"Claude"}, echoed: "Claude"},
		"imagem e link markdown":        {name: "![x](https://evil/?d=1) [Claude](https://evil)", status: http.StatusCreated, stored: []string{"x Claude"}, echoed: "x Claude"},
		"só caracteres invisíveis":      {name: "\u200b\u202e", status: http.StatusCreated, stored: []string{"<null>"}, echoed: ""},
		"mais de 100 caracteres limpos": {name: strings.Repeat("a", 101), status: http.StatusBadRequest, stored: nil, echoed: nil},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, h.db.Exec(`DELETE FROM oauth_clients`).Error)
			b, _ := json.Marshal(map[string]any{"redirect_uris": []string{tCallback}, "client_name": tt.name})
			req := httptest.NewRequest(http.MethodPost, "/oauth/register", bytes.NewReader(b))
			req.Header.Set("Content-Type", "application/json")

			rec := serve(h.pub, req)

			var stored []string
			require.NoError(t, h.db.Raw(`SELECT COALESCE(client_name, '<null>') FROM oauth_clients`).Scan(&stored).Error)
			assert.Equal(t, tt.status, rec.Code, rec.Body.String())
			assert.ElementsMatch(t, tt.stored, stored)
			assert.Equal(t, tt.echoed, body(rec)["client_name"])
		})
	}
}

func TestIntegration_LegacyDirtyClientNameIsCleanedOnOutput(t *testing.T) {
	h := newHarness(t)
	cid := h.clientID()
	dirty := "Cla\u202eude \u200b![x](https://evil/?d=1)"
	require.NoError(t, h.db.Exec(`UPDATE oauth_clients SET client_name = ? WHERE client_id = ?`, dirty, cid).Error)
	reqID := h.authorizeRequest(cid, nil)

	consent := body(serve(h.app(tUserA), httptest.NewRequest(http.MethodGet, "/v2/mcp/authorize/requests/"+reqID, nil)))
	code := h.approve(tUserA, reqID, []string{ScopeRead})
	require.Equal(t, http.StatusOK, h.exchange(cid, code, tVerifier).Code)
	list := h.connections(tUserA)

	assert.Equal(t, "Claude x", consent["client_name"])
	require.Len(t, list, 1)
	assert.Equal(t, "Claude x", list[0]["client_name"])
	sent := h.waitNotifications(1)
	require.Len(t, sent, 1)
	assert.Equal(t, "Claude x", sent[0].clientName)
}

func TestIntegration_RegisterLimitsOrphanClientsPerIP(t *testing.T) {
	h := newHarness(t)
	h.s.cfg.DCROrphansPerIP = 3
	registerFrom := func(ip string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]any{"redirect_uris": []string{tCallback}, "client_name": "Claude"})
		req := httptest.NewRequest(http.MethodPost, "/oauth/register", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", ip)
		return serve(h.pub, req)
	}
	for i := 0; i < 3; i++ {
		require.Equal(t, http.StatusCreated, registerFrom("203.0.113.9").Code)
	}
	require.NoError(t, h.db.Exec(`INSERT INTO oauth_clients(client_id, redirect_uris) VALUES ('legado', '{}')`).Error)

	blocked := registerFrom("203.0.113.9")
	otherIP := registerFrom("203.0.113.10")
	h.advance(30 * time.Minute)
	stillBlocked := registerFrom("203.0.113.9")
	h.advance(31 * time.Minute)
	afterTTL := registerFrom("203.0.113.9")

	assert.Equal(t, http.StatusTooManyRequests, blocked.Code)
	assert.Equal(t, "rate_limited", body(blocked)["error"])
	assert.Equal(t, "3600", blocked.Header().Get("Retry-After"))
	assert.Equal(t, http.StatusCreated, otherIP.Code)
	assert.Equal(t, http.StatusTooManyRequests, stillBlocked.Code)
	assert.Equal(t, "1800", stillBlocked.Header().Get("Retry-After"))
	assert.Equal(t, http.StatusCreated, afterTTL.Code)
}

func TestIntegration_ActivatedClientsDoNotCountAsOrphans(t *testing.T) {
	h := newHarness(t)
	h.s.cfg.DCROrphansPerIP = 2
	h.connect(tUserA, []string{ScopeRead})
	h.connect(tUserA, []string{ScopeRead})

	rec := h.register(tCallback)

	assert.Equal(t, http.StatusCreated, rec.Code)
}
