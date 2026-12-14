// Package mcp monta o servidor MCP do Personal Finance (AYD-008): Streamable HTTP stateless,
// respostas JSON, autenticado pelo token opaco do pacote oauth.
package mcp

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"personal-finance/internal/mcp/oauth"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/pkg/log"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// TokenVerifier valida o Bearer do /mcp (implementado por *oauth.Server).
type TokenVerifier interface {
	VerifyAccessToken(ctx context.Context, token string) (*oauth.Principal, error)
}

type Options struct {
	Config   oauth.Config
	Verifier TokenVerifier
	Deps     Deps
}

const (
	callsPerMinute = 120 // AYD-008 §5, por conexão
)

type principalKey struct{}

func withPrincipal(ctx context.Context, p *oauth.Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

func principalFrom(ctx context.Context) *oauth.Principal {
	p, _ := ctx.Value(principalKey{}).(*oauth.Principal)
	return p
}

// callGuard aplica a cota de tool calls por conexão (em memória: exata com 1 instância).
type callGuard struct{ calls *rateLimiter }

func (g *callGuard) allow(p *oauth.Principal, now time.Time) bool {
	return g.calls.Allow(p.ConnectionID, now)
}

// NewServer monta o servidor MCP com as tools de leitura e devolve o mapa tool→escopo.
func NewServer(d Deps) (*sdk.Server, toolScope) {
	srv := sdk.NewServer(
		&sdk.Implementation{Name: "personal-finance", Title: "Personal Finance", Version: CatalogVersion},
		&sdk.ServerOptions{
			Instructions: Instructions,
			Capabilities: &sdk.ServerCapabilities{Tools: &sdk.ToolCapabilities{ListChanged: false}},
		},
	)
	scopes := toolScope{}
	guard := &callGuard{calls: newRateLimiter(callsPerMinute, time.Minute)}
	registerReadTools(srv, scopes, guard, d)

	// tools/list mostra só as tools que o escopo da conexão permite.
	srv.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			res, err := next(ctx, method, req)
			if err != nil || method != "tools/list" {
				return res, err
			}
			lr, ok := res.(*sdk.ListToolsResult)
			if !ok {
				return res, err
			}
			pr := principalFrom(ctx)
			kept := make([]*sdk.Tool, 0, len(lr.Tools))
			for _, t := range lr.Tools {
				if pr != nil && pr.HasScope(scopes[t.Name]) {
					kept = append(kept, t)
				}
			}
			lr.Tools = kept
			return lr, nil
		}
	})
	return srv, scopes
}

// NewHandler devolve o http.Handler do /mcp.
// Ordem: Origin (403) → método (405) → Bearer (401) → JSON-RPC (SDK).
func NewHandler(o Options) http.Handler {
	srv, _ := NewServer(o.Deps)
	stream := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return srv },
		&sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	h := &handler{cfg: o.Config, verifier: o.Verifier, stream: stream}
	h.allowedOrigins = map[string]bool{"https://claude.ai": true, "https://claude.com": true, "https://chatgpt.com": true}
	if o.Config.WebAppURL != "" {
		h.allowedOrigins[o.Config.WebAppURL] = true
	}
	return h
}

type handler struct {
	cfg            oauth.Config
	verifier       TokenVerifier
	stream         http.Handler
	allowedOrigins map[string]bool
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if origin := r.Header.Get("Origin"); origin != "" && !h.allowedOrigins[origin] {
		writeJSONError(w, http.StatusForbidden, "origin não permitida")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSONError(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	token, ok := bearerToken(r)
	if !ok {
		h.unauthorized(w, false)
		return
	}
	pr, err := h.verifier.VerifyAccessToken(r.Context(), token)
	if err != nil {
		if errors.Is(err, oauth.ErrInvalidToken) {
			h.unauthorized(w, true)
			return
		}
		log.ErrorContext(r.Context(), "mcp verify token", log.Err(err))
		writeJSONError(w, http.StatusInternalServerError, "erro interno")
		return
	}

	// Os usecases existentes leem o usuário do contexto: o dono da conexão vira o usuário da chamada.
	ctx := authentication.ContextWithAuth(r.Context(), authentication.AuthContext{UserID: pr.UserID, Plan: pr.Plan, Role: authentication.RoleUser})
	ctx = context.WithValue(ctx, authentication.UserID, pr.UserID) //nolint:staticcheck // chave string usada pelo app inteiro
	ctx = withPrincipal(ctx, pr)

	info := &auth.TokenInfo{Scopes: pr.Scopes, Expiration: pr.ExpiresAt, UserID: pr.ConnectionID.String()}
	auth.RequireBearerToken(func(context.Context, string, *http.Request) (*auth.TokenInfo, error) {
		return info, nil
	}, &auth.RequireBearerTokenOptions{AllowMissingExpiration: true})(h.stream).ServeHTTP(w, r.WithContext(ctx))
}

func bearerToken(r *http.Request) (string, bool) {
	f := strings.Fields(r.Header.Get("Authorization"))
	if len(f) != 2 || !strings.EqualFold(f[0], "Bearer") {
		return "", false
	}
	return f[1], true
}

func (h *handler) unauthorized(w http.ResponseWriter, invalid bool) {
	v := `Bearer resource_metadata="` + h.cfg.ResourceMetadataURL() + `", scope="` + oauth.ScopeRead + `"`
	if invalid {
		v += `, error="invalid_token"`
	}
	w.Header().Set("WWW-Authenticate", v)
	writeJSONError(w, http.StatusUnauthorized, "unauthorized")
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"error":"` + msg + `"}`))
}
