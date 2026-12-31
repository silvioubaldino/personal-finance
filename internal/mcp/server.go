package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"personal-finance/internal/mcp/oauth"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/pkg/log"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type TokenVerifier interface {
	VerifyAccessToken(ctx context.Context, token string) (*oauth.Principal, error)
}

type Options struct {
	Config   oauth.Config
	Verifier TokenVerifier
	Deps     Deps
}

const (
	callsPerMinute = 120
)

type principalKey struct{}

func withPrincipal(ctx context.Context, p *oauth.Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

func principalFrom(ctx context.Context) *oauth.Principal {
	p, _ := ctx.Value(principalKey{}).(*oauth.Principal)
	return p
}

type callGuard struct{ calls, prepares *rateLimiter }

func (g *callGuard) allow(p *oauth.Principal, now time.Time) bool {
	return g.calls.Allow(p.ConnectionID, now)
}

func (g *callGuard) allowPrepare(p *oauth.Principal, now time.Time) bool {
	return g.prepares.Allow(p.ConnectionID, now)
}

const serverDescription = "Leia, adicione e edite suas finanças do Personal Finance, sempre com sua confirmação antes de gravar."

func serverInfo(webAppURL string) *sdk.Implementation {
	return &sdk.Implementation{
		Name:        "personal-finance",
		Title:       "Personal Finance",
		Description: serverDescription,
		Version:     CatalogVersion,
		WebsiteURL:  webAppURL + "/conecte-sua-ia",
		Icons:       []sdk.Icon{{Source: webAppURL + "/icon.png", MIMEType: "image/png"}},
	}
}

func NewServer(d Deps) (*sdk.Server, toolScope) {
	srv := sdk.NewServer(
		serverInfo(d.WebAppURL),
		&sdk.ServerOptions{
			Instructions: Instructions,
			Capabilities: &sdk.ServerCapabilities{Tools: &sdk.ToolCapabilities{ListChanged: false}},
		},
	)
	scopes := toolScope{}
	guard := &callGuard{calls: newRateLimiter(callsPerMinute, time.Minute), prepares: newRateLimiter(preparesPerMin, time.Minute)}
	registerReadTools(srv, scopes, guard, d)
	registerWriteTools(srv, scopes, guard, d)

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

func NewHandler(o Options) http.Handler {
	srv, scopes := NewServer(o.Deps)
	stream := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return srv },
		&sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	return &handler{cfg: o.Config, verifier: o.Verifier, stream: stream, scopes: scopes}
}

type handler struct {
	cfg      oauth.Config
	verifier TokenVerifier
	stream   http.Handler
	scopes   toolScope
}

const (
	corsMethods = "POST, OPTIONS"
	corsHeaders = "Authorization, Content-Type, Accept, Mcp-Protocol-Version, Mcp-Session-Id"
	corsExpose  = "WWW-Authenticate, Mcp-Session-Id"
)

const maxRPCBody = 1 << 20

type rpcMessage struct {
	Method string `json:"method"`
	Params struct {
		Name string `json:"name"`
	} `json:"params"`
}

func calledTools(body []byte) []string {
	trimmed := bytes.TrimSpace(body)
	var msgs []rpcMessage
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &msgs); err != nil {
			return nil
		}
	} else {
		var m rpcMessage
		if err := json.Unmarshal(trimmed, &m); err != nil {
			return nil
		}
		msgs = []rpcMessage{m}
	}
	var names []string
	for _, m := range msgs {
		if m.Method == "tools/call" {
			names = append(names, m.Params.Name)
		}
	}
	return names
}

func (h *handler) lacksWriteScope(w http.ResponseWriter, r *http.Request, pr *oauth.Principal) (denied bool, failed bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRPCBody))
	if err != nil {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "corpo muito grande")
		return false, true
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	if pr.HasScope(oauth.ScopeWrite) {
		return false, false
	}
	for _, name := range calledTools(body) {
		if h.scopes[name] == oauth.ScopeWrite {
			return true, false
		}
	}
	return false, false
}

func (h *handler) insufficientScope(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer error="insufficient_scope", scope="`+oauth.ScopeRead+` `+oauth.ScopeWrite+
		`", resource_metadata="`+h.cfg.ResourceMetadataURL()+`"`)
	writeJSONError(w, http.StatusForbidden, "insufficient_scope")
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if origin != "" && !h.cfg.OriginAllowed(origin) {
		writeJSONError(w, http.StatusForbidden, "origin não permitida")
		return
	}
	h.cfg.ApplyCORS(w.Header(), origin, "", "", corsExpose)
	if r.Method == http.MethodOptions {
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Methods", corsMethods)
			w.Header().Set("Access-Control-Allow-Headers", corsHeaders)
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		w.WriteHeader(http.StatusNoContent)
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

	if denied, failed := h.lacksWriteScope(w, r, pr); failed {
		return
	} else if denied {
		h.insufficientScope(w)
		return
	}

	ctx := authentication.ContextWithAuth(r.Context(), authentication.AuthContext{UserID: pr.UserID, Plan: pr.Plan, Role: authentication.RoleUser})
	ctx = context.WithValue(ctx, authentication.UserID, pr.UserID) //nolint:staticcheck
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
	v := `Bearer resource_metadata="` + h.cfg.ResourceMetadataURL() + `", scope="` + oauth.ScopeRead + ` ` + oauth.ScopeWrite + `"`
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
