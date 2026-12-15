package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/repository"
	"personal-finance/internal/usecase"

	"github.com/google/uuid"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestCheckAmount(t *testing.T) {
	tests := []struct {
		name    string
		value   float64
		message string
	}{
		{"valor válido", 42.5, ""},
		{"centavos exatos", 0.01, ""},
		{"zero", 0, "amount deve ser positivo"},
		{"negativo", -3, "amount deve ser positivo"},
		{"três casas decimais", 10.123, "amount deve ter no máximo 2 casas decimais"},
		{"acima do máximo", 1000000000, "amount acima do máximo permitido"},
		{"no máximo", 999999999.99, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkAmount(tt.value)

			if tt.message == "" {
				assert.NoError(t, err)
				return
			}
			var te *ToolError
			assert.True(t, errors.As(err, &te))
			assert.Equal(t, "invalid_input", te.Code)
			assert.Equal(t, tt.message, te.Message)
		})
	}
}

func TestParseWriteDate(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"data válida", "2026-12-14", false},
		{"formato inválido", "14/12/2026", true},
		{"antes de 2000", "1999-12-31", true},
		{"depois de 2100", "2101-01-01", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseWriteDate("date", tt.input)

			assert.Equal(t, tt.wantErr, err != nil)
		})
	}
}

func TestParseMonth(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		year, month int
		wantErr     bool
	}{
		{"mês válido", "2026-12", 2026, 12, false},
		{"com dia", "2026-12-01", 0, 0, true},
		{"mês 13", "2026-13", 0, 0, true},
		{"ano fora", "1990-01", 0, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			year, month, err := parseMonth(tt.input)

			assert.Equal(t, []any{tt.year, tt.month, tt.wantErr}, []any{year, month, err != nil})
		})
	}
}

func TestMapWriteErr(t *testing.T) {
	d := Deps{WebAppURL: "https://app.test"}
	tests := []struct {
		name string
		err  error
		code string
	}{
		{"limite de movimentações", fmt.Errorf("x: %w", usecase.ErrMovementLimitReached), "limit_reached"},
		{"limite de carteiras", usecase.ErrWalletLimitReached, "limit_reached"},
		{"limite de cartões", usecase.ErrCreditCardLimitReached, "limit_reached"},
		{"saldo insuficiente", domain.ErrWalletInsufficient, "invalid_input"},
		{"limite do cartão", domain.ErrCreditLimitInsufficient, "invalid_input"},
		{"conflito de domínio", domain.ErrConflict, "invalid_input"},
		{"mesma carteira", usecase.ErrSameWalletTransfer, "invalid_input"},
		{"carteira inexistente", repository.ErrWalletNotFound, "not_found"},
		{"registro inexistente", gorm.ErrRecordNotFound, "not_found"},
		{"erro desconhecido", errors.New("boom"), "internal_error"},
		{"tool error preservado", &ToolError{Code: "conflict", Message: "m"}, "conflict"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := d.mapWriteErr(tt.err)

			var te *ToolError
			assert.True(t, errors.As(err, &te))
			assert.Equal(t, tt.code, te.Code)
			assert.NotContains(t, err.Error(), "upgrade")
			assert.NotContains(t, err.Error(), "http")
		})
	}
	assert.NoError(t, d.mapWriteErr(nil))
}

func TestIndexedPrefixesMessage(t *testing.T) {
	original := invalidInput("amount deve ser positivo")

	err := indexed("movements", 2, original)

	var te *ToolError
	assert.True(t, errors.As(err, &te))
	assert.Equal(t, "movements[2]: amount deve ser positivo", te.Message)
	assert.Equal(t, "amount deve ser positivo", original.(*ToolError).Message)
}

func TestFormatHelpers(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"data brasileira", brDate("2026-12-14"), "14/12/2026"},
		{"data inválida preservada", brDate("xx"), "xx"},
		{"despesa", kindWord(false), "despesa"},
		{"receita", kindWord(true), "receita"},
		{"rótulo despesa", kindLabel(false), "Despesa"},
		{"paga", paidWord(true), "paga"},
		{"pendente", paidWord(false), "pendente"},
		{"rótulo paga", paidLabel(true), "Paga"},
		{"categoria com sub", categoryLabel("Alimentação", "Restaurante"), "Alimentação › Restaurante"},
		{"categoria sem sub", categoryLabel("Alimentação", ""), "Alimentação"},
		{"parcelas", installmentText(3, 33.33, 99.99), "3x de R$ 33,33 (total R$ 99,99)"},
		{"prefixo único", itemPrefix(0, 1, "Despesa"), "Despesa"},
		{"prefixo em lote", itemPrefix(1, 3, "Despesa"), "2. Despesa"},
		{"junção", joinSentences([]string{"a", "b"}), "a; b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.got)
		})
	}
}

func TestChangeConstructors(t *testing.T) {
	updated := newChange("Valor", "R$ 40,00", "R$ 42,00")
	created := createdChange("Valor", "R$ 42,00")

	assert.Equal(t, "R$ 40,00", *updated.Before)
	assert.Equal(t, "R$ 42,00", *updated.After)
	assert.Nil(t, created.Before)
	assert.Equal(t, "R$ 42,00", *created.After)
}

func TestMoneyPredicates(t *testing.T) {
	tests := []struct {
		name  string
		value float64
		cents bool
	}{
		{"inteiro", 10, true},
		{"centavos", 10.55, true},
		{"fração de centavo", 10.555, false},
		{"flutuante impreciso", 0.1 + 0.2, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.cents, isCents(tt.value))
		})
	}
	assert.True(t, samePrice(10.001, 10.003))
	assert.False(t, samePrice(10, 10.01))
}

func TestUUIDArrayRoundTrip(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	tests := []struct {
		name string
		ids  []uuid.UUID
		text string
	}{
		{"vazio", []uuid.UUID{}, "{}"},
		{"um", []uuid.UUID{a}, "{" + a.String() + "}"},
		{"dois", []uuid.UUID{a, b}, "{" + a.String() + "," + b.String() + "}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.text, formatUUIDArray(tt.ids))
			assert.Equal(t, tt.ids, parseUUIDArray(tt.text))
		})
	}
}

func TestCalledTools(t *testing.T) {
	tests := []struct {
		name string
		body string
		want []string
	}{
		{"chamada única", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"confirm_write"}}`, []string{"confirm_write"}},
		{"lote", `[{"method":"tools/list"},{"method":"tools/call","params":{"name":"a"}},{"method":"tools/call","params":{"name":"b"}}]`, []string{"a", "b"}},
		{"outro método", `{"method":"tools/list","params":{"name":"x"}}`, nil},
		{"json inválido", `{`, nil},
		{"vazio", ``, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, calledTools([]byte(tt.body)))
		})
	}
}

func TestHandler_WriteToolWithoutScopeIs403(t *testing.T) {
	h := newTestHandler(&fakeWallets{})
	tests := []struct {
		name   string
		token  string
		body   string
		status int
	}{
		{"escrita com token só de leitura", tokRead, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"prepare_movements","arguments":{}}}`, http.StatusForbidden},
		{"escrita dentro de lote", tokRead, `[{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_wallets"}},{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"confirm_write"}}]`, http.StatusForbidden},
		{"leitura com token de leitura", tokRead, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_wallets","arguments":{}}}`, http.StatusOK},
		{"listagem com token de leitura", tokRead, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := post(h, tt.token, tt.body)

			assert.Equal(t, tt.status, rec.Code)
			if tt.status == http.StatusForbidden {
				assert.Contains(t, rec.Header().Get("WWW-Authenticate"), `error="insufficient_scope"`)
				assert.Contains(t, rec.Header().Get("WWW-Authenticate"), `scope="finance:read finance:write"`)
				assert.Contains(t, rec.Header().Get("WWW-Authenticate"), `resource_metadata="https://mcp.test/.well-known/oauth-protected-resource"`)
			}
		})
	}
}

func TestPrepareRateLimiterWindow(t *testing.T) {
	id := uuid.New()
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	l := newRateLimiter(preparesPerMin, time.Minute)
	for i := 0; i < preparesPerMin; i++ {
		assert.True(t, l.Allow(id, now))
	}

	blocked := l.Allow(id, now.Add(30*time.Second))
	afterWindow := l.Allow(id, now.Add(61*time.Second))
	other := l.Allow(uuid.New(), now)

	assert.False(t, blocked)
	assert.True(t, afterWindow)
	assert.True(t, other)
}

func TestDateRegressionsUseUTCMidnight(t *testing.T) {
	midnight := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	empty := time.Time{}

	period, err := periodOf("2026-12-01", "2026-12-31")

	assert.NoError(t, err)
	assert.Equal(t, midnight, period.From)
	assert.Equal(t, "2026-12-01", dateStr(&midnight))
	assert.Equal(t, "", dateStr(&empty))
	assert.Equal(t, "", dateStr(nil))
}

func post(h http.Handler, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestJSONResultCarriesConfirmationInText(t *testing.T) {
	out := PrepareOut{ConfirmationID: "c-1", ExpiresAt: "2026-12-15T21:00:00Z", Summary: "Criar despesa", Changes: []Change{}, Effects: []Change{}, Warnings: []string{}}

	res, got, err := jsonResult("Criar despesa\n\nNada foi gravado.", out)

	require.NoError(t, err)
	assert.Equal(t, out, got)
	require.Len(t, res.Content, 2)
	var back PrepareOut
	require.NoError(t, json.Unmarshal([]byte(res.Content[1].(*sdk.TextContent).Text), &back))
	assert.Equal(t, out, back)
	assert.Equal(t, "Criar despesa\n\nNada foi gravado.", res.Content[0].(*sdk.TextContent).Text)
}
