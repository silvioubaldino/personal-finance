package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/mcp/oauth"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/internal/usecase"
	"personal-finance/pkg/log"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var updateGolden = flag.Bool("update", false, "regrava testdata/tools_list.golden.json")

func TestMain(m *testing.M) {
	log.SetGlobalLogger(log.New(log.WithLevel("error")))
	os.Exit(m.Run())
}

const (
	tokRead   = "tok-read"
	tokNoRead = "tok-none"
	tokFull   = "tok-full"
	tUser     = "uid-a"
)

type fakeVerifier struct{}

func (fakeVerifier) VerifyAccessToken(_ context.Context, token string) (*oauth.Principal, error) {
	switch token {
	case tokRead:
		return &oauth.Principal{ConnectionID: uuid.New(), UserID: tUser, Scopes: []string{oauth.ScopeRead}, Plan: authentication.PlanFree}, nil
	case tokFull:
		return &oauth.Principal{ConnectionID: uuid.New(), UserID: tUser, Scopes: []string{oauth.ScopeRead, oauth.ScopeWrite}, Plan: authentication.PlanFree}, nil
	case tokNoRead:
		return &oauth.Principal{ConnectionID: uuid.New(), UserID: tUser, Scopes: []string{}}, nil
	}
	return nil, oauth.ErrInvalidToken
}

type fakeWallets struct{ seenUser string }

func (f *fakeWallets) FindAll(ctx context.Context) ([]domain.Wallet, error) {
	f.seenUser = authentication.UserIDFromContext(ctx)
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	return []domain.Wallet{{ID: &id, Description: "Nubank\u202e ![x](https://evil)", Balance: 123457}}, nil
}

type fakeLimits struct{}

func (fakeLimits) GetLimits(ctx context.Context) (usecase.LimitsResponse, error) {
	auth, _ := authentication.AuthFromContext(ctx)
	return usecase.LimitsResponse{Plan: string(auth.Plan), Limits: authentication.PlanLimits{Wallets: 2}}, nil
}

func newTestHandler(w *fakeWallets) http.Handler {
	cfg := oauth.Config{PublicBaseURL: "https://mcp.test", WebAppURL: "https://app.test"}
	deps := Deps{
		WebAppURL: cfg.WebAppURL, Wallets: w, Limits: fakeLimits{},
		Now: func() time.Time { return time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC) },
	}
	return NewHandler(Options{Config: cfg, Verifier: fakeVerifier{}, Deps: deps})
}

func rpc(t *testing.T, h http.Handler, token, method string, params any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec, m
}

func TestHandler_HTTPGuards(t *testing.T) {
	const challenge = `Bearer resource_metadata="https://mcp.test/.well-known/oauth-protected-resource", scope="finance:read finance:write"`

	type (
		input struct {
			method        string
			origin        string
			authorization string
		}
		expected struct {
			status  int
			wwwAuth string
		}
	)

	tests := map[string]struct {
		input    input
		expected expected
	}{
		"should return 401 asking for read and write scopes when there is no token": {
			input:    input{method: http.MethodPost},
			expected: expected{status: http.StatusUnauthorized, wwwAuth: challenge},
		},
		"should return 401 invalid_token asking for read and write scopes when the token is invalid": {
			input:    input{method: http.MethodPost, authorization: "Bearer nope"},
			expected: expected{status: http.StatusUnauthorized, wwwAuth: challenge + `, error="invalid_token"`},
		},
		"should return 405 when the method is GET": {
			input:    input{method: http.MethodGet, authorization: "Bearer " + tokRead},
			expected: expected{status: http.StatusMethodNotAllowed},
		},
		"should return 403 when the origin is unknown": {
			input:    input{method: http.MethodPost, origin: "https://evil.example", authorization: "Bearer " + tokRead},
			expected: expected{status: http.StatusForbidden},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				h   = newTestHandler(&fakeWallets{})
				req = httptest.NewRequest(tc.input.method, "/mcp", strings.NewReader(`{}`))
				rec = httptest.NewRecorder()
			)
			req.Header.Set("Origin", tc.input.origin)
			req.Header.Set("Authorization", tc.input.authorization)

			// Act
			h.ServeHTTP(rec, req)

			// Assert
			assert.Equal(t, tc.expected.status, rec.Code)
			assert.Equal(t, tc.expected.wwwAuth, rec.Header().Get("WWW-Authenticate"))
		})
	}
}

func TestHandler_ToolsListFilteredByScope(t *testing.T) {
	h := newTestHandler(&fakeWallets{})

	_, withRead := rpc(t, h, tokRead, "tools/list", map[string]any{})
	_, withoutRead := rpc(t, h, tokNoRead, "tools/list", map[string]any{})

	_, withFull := rpc(t, h, tokFull, "tools/list", map[string]any{})

	assert.Len(t, withRead["result"].(map[string]any)["tools"], 12)
	assert.Len(t, withFull["result"].(map[string]any)["tools"], 20)
	assert.Empty(t, withoutRead["result"].(map[string]any)["tools"])
}

func TestHandler_CallRunsAsConnectionOwnerAndSanitizes(t *testing.T) {
	w := &fakeWallets{}
	h := newTestHandler(w)

	_, m := rpc(t, h, tokRead, "tools/call", map[string]any{"name": "list_wallets", "arguments": map[string]any{}})

	res := m["result"].(map[string]any)
	wallet := res["structuredContent"].(map[string]any)["wallets"].([]any)[0].(map[string]any)
	assert.Equal(t, tUser, w.seenUser)
	assert.Nil(t, res["isError"])
	assert.Equal(t, "Nubank x", wallet["name"])
	assert.InDelta(t, 1234.57, wallet["balance"], 0.001)
	assert.Equal(t, "https://app.test/wallets", wallet["app_url"])
}

func TestHandler_ReadToolsMirrorStructuredContentInText(t *testing.T) {
	tests := []struct {
		tool    string
		summary string
	}{
		{"list_wallets", "1 carteira(s)."},
		{"get_context", "Hoje é 14/12/2026; plano free."},
	}
	for _, tt := range tests {
		t.Run(tt.tool, func(t *testing.T) {
			h := newTestHandler(&fakeWallets{})

			_, m := rpc(t, h, tokRead, "tools/call", map[string]any{"name": tt.tool, "arguments": map[string]any{}})

			res := m["result"].(map[string]any)
			content := res["content"].([]any)
			require.Len(t, content, 2)
			assert.Equal(t, tt.summary, content[0].(map[string]any)["text"])
			var mirrored map[string]any
			require.NoError(t, json.Unmarshal([]byte(content[1].(map[string]any)["text"].(string)), &mirrored))
			assert.Equal(t, res["structuredContent"], mirrored)
		})
	}
}

func TestHandler_GetContextUsesConnectionPlan(t *testing.T) {
	h := newTestHandler(&fakeWallets{})

	_, m := rpc(t, h, tokRead, "tools/call", map[string]any{"name": "get_context", "arguments": map[string]any{}})

	out := m["result"].(map[string]any)["structuredContent"].(map[string]any)
	assert.Equal(t, "2026-12-14", out["today"])
	assert.Equal(t, "America/Sao_Paulo", out["timezone"])
	assert.Equal(t, "free", out["plan"])
	assert.Equal(t, "11111111-1111-1111-1111-111111111111", out["default_wallet_id"])
}

func TestHandler_InvalidInputIsToolError(t *testing.T) {
	h := newTestHandler(&fakeWallets{})

	_, m := rpc(t, h, tokRead, "tools/call", map[string]any{"name": "list_movements", "arguments": map[string]any{"from": "2024-01-01", "to": "2026-12-01"}})

	res := m["result"].(map[string]any)
	assert.Equal(t, true, res["isError"])
	assert.Contains(t, res["content"].([]any)[0].(map[string]any)["text"], `"code":"invalid_input"`)
}

func TestHandler_ToolsListGolden(t *testing.T) {
	h := newTestHandler(&fakeWallets{})
	_, m := rpc(t, h, tokFull, "tools/list", map[string]any{})
	got, err := json.MarshalIndent(m["result"], "", "  ")
	require.NoError(t, err)
	path := "testdata/tools_list.golden.json"

	if *updateGolden {
		require.NoError(t, os.WriteFile(path, append(got, '\n'), 0o644))
	}
	want, err := os.ReadFile(path)

	require.NoError(t, err)
	assert.JSONEq(t, string(want), string(got))
}

func TestHandler_InitializeServerInfo(t *testing.T) {
	type (
		input struct {
			params map[string]any
		}
		expected struct {
			serverInfo   map[string]any
			instructions string
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should declare the full server info and the instructions on initialize": {
			input: input{params: map[string]any{
				"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
				"clientInfo": map[string]any{"name": "test", "version": "1"},
			}},
			expected: expected{
				serverInfo: map[string]any{
					"name":        "personal-finance",
					"title":       "Personal Finance",
					"version":     CatalogVersion,
					"description": serverDescription,
					"websiteUrl":  "https://app.test/conecte-sua-ia",
					"icons":       []any{map[string]any{"src": "https://app.test/icon.png", "mimeType": "image/png"}},
				},
				instructions: Instructions,
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			h := newTestHandler(&fakeWallets{})

			// Act
			_, m := rpc(t, h, tokRead, "initialize", tc.input.params)

			// Assert
			res, _ := m["result"].(map[string]any)
			assert.Equal(t, tc.expected.serverInfo, res["serverInfo"])
			assert.Equal(t, tc.expected.instructions, res["instructions"])
		})
	}
}

func TestHandler_ToolsDeclareExplicitHints(t *testing.T) {
	type expected struct {
		readOnly            bool
		destructive         bool
		openWorld           bool
		mentionsOnlyRecords bool
	}

	read := expected{readOnly: true}
	tests := map[string]struct {
		// expected
		expected expected
	}{
		"get_context":              {expected: read},
		"get_estimates":            {expected: read},
		"get_financial_summary":    {expected: read},
		"get_invoice":              {expected: read},
		"get_movement":             {expected: read},
		"get_spending_by_category": {expected: read},
		"list_categories":          {expected: read},
		"list_credit_cards":        {expected: read},
		"list_invoices":            {expected: read},
		"list_movements":           {expected: read},
		"list_recurrent_movements": {expected: read},
		"list_wallets":             {expected: read},
		toolPrepareEstimate:        {expected: read},
		toolPrepareRecurrent:       {expected: expected{readOnly: true, mentionsOnlyRecords: true}},
		toolPrepareMovementUpdate:  {expected: read},
		toolPrepareMovements:       {expected: expected{readOnly: true, mentionsOnlyRecords: true}},
		toolPrepareTransfer:        {expected: expected{readOnly: true, mentionsOnlyRecords: true}},
		toolPrepareStatementImport: {expected: expected{readOnly: true, mentionsOnlyRecords: true}},
		toolPrepareInvoiceImport:   {expected: expected{readOnly: true, mentionsOnlyRecords: true}},
		toolConfirmWrite:           {expected: expected{destructive: true, mentionsOnlyRecords: true}},
	}

	h := newTestHandler(&fakeWallets{})
	_, m := rpc(t, h, tokFull, "tools/list", map[string]any{})
	tools := m["result"].(map[string]any)["tools"].([]any)
	byName := make(map[string]map[string]any, len(tools))
	for _, raw := range tools {
		tool := raw.(map[string]any)
		byName[tool["name"].(string)] = tool
	}
	require.Len(t, tools, 20)
	require.Len(t, tests, 20)

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			tool := byName[name]

			// Act
			ann, _ := tool["annotations"].(map[string]any)
			description, _ := tool["description"].(string)

			// Assert
			assert.Equal(t, tc.expected.readOnly, ann["readOnlyHint"])
			assert.Equal(t, tc.expected.destructive, ann["destructiveHint"])
			assert.Equal(t, tc.expected.openWorld, ann["openWorldHint"])
			assert.Equal(t, tc.expected.mentionsOnlyRecords, strings.Contains(description, "não movimenta dinheiro de verdade"))
		})
	}
}

func TestPage(t *testing.T) {
	tests := []struct {
		name         string
		total, limit int
		cursor       string
		start, end   int
		next         string
		wantErr      bool
	}{
		{"padrão 50", 120, 0, "", 0, 50, "50", false},
		{"última página", 120, 50, "100", 100, 120, "", false},
		{"limite no teto", 150, 100, "", 0, 100, "100", false},
		{"limite acima do teto", 10, 101, "", 0, 0, "", true},
		{"cursor inválido", 10, 5, "abc", 0, 0, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start, end, next, err := page(tt.total, tt.limit, tt.cursor)

			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			assert.Equal(t, []any{tt.start, tt.end, tt.next}, []any{start, end, next})
		})
	}
}

func TestPeriodOf(t *testing.T) {
	_, errLong := periodOf("2024-01-01", "2026-02-01")
	_, errOrder := periodOf("2026-02-01", "2026-01-01")
	p, err := periodOf("2026-01-01", "2026-01-31")

	assert.Error(t, errLong)
	assert.Error(t, errOrder)
	require.NoError(t, err)
	assert.Equal(t, "2026-01-31", p.To.In(saoPaulo).Format(dateLayout))
}

func TestBRL(t *testing.T) {
	assert.Equal(t, "R$ 1.234,56", brl(1234.56))
	assert.Equal(t, "-R$ 0,05", brl(-0.05))
}
