package oauth

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

const DefaultRedirectURIs = "https://claude.ai/api/mcp/auth_callback,https://chatgpt.com/connector_platform_oauth_redirect"

type Config struct {
	PublicBaseURL       string
	WebAppURL           string
	AllowedRedirectURIs []string
	TrustedProxies      []string
	DCROrphansPerIP     int
	DirectoryURLClaude  string
	DirectoryURLChatGPT string
}

const DefaultDCROrphansPerIP = 20

const DefaultTrustedProxies = "169.254.0.0/16,127.0.0.1/32,::1/128"

var staticAllowedOrigins = []string{"https://claude.ai", "https://claude.com", "https://chatgpt.com"}

func (c Config) OriginAllowed(origin string) bool {
	if slices.Contains(staticAllowedOrigins, origin) {
		return true
	}
	return c.WebAppURL != "" && origin == c.WebAppURL
}

const resourcePath = "/mcp"

func (c Config) Resource() string { return c.PublicBaseURL + resourcePath }

// issuerOf recupera o issuer a partir do resource gravado no pedido. A decisão é atendida pela api
// normal, que não tem a config do servidor MCP (nem garantia de MCP_PUBLIC_BASE_URL).
func issuerOf(resource string) string { return strings.TrimSuffix(resource, resourcePath) }

func (c Config) ResourceMetadataURL() string {
	return c.PublicBaseURL + "/.well-known/oauth-protected-resource"
}

var ErrInvalidConfig = errors.New("configuração do MCP inválida")

func LoadConnectInfoConfig(get func(string) string) (Config, error) {
	var c Config
	base := strings.TrimSpace(get("MCP_PUBLIC_BASE_URL"))
	if err := validatePublicBaseURL(base); err != nil {
		return c, fmt.Errorf("%w: MCP_PUBLIC_BASE_URL: %w", ErrInvalidConfig, err)
	}
	c.PublicBaseURL = base
	c.DirectoryURLClaude = directoryURL(get("MCP_DIRECTORY_URL_CLAUDE"))
	c.DirectoryURLChatGPT = directoryURL(get("MCP_DIRECTORY_URL_CHATGPT"))
	return c, nil
}

func LoadConfig(production bool, get func(string) string) (Config, error) {
	c, err := LoadConnectInfoConfig(get)
	if err != nil {
		return c, err
	}
	if err := loadServerConfig(&c, production, get); err != nil {
		return c, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	return c, nil
}

func loadServerConfig(c *Config, production bool, get func(string) string) error {
	web := strings.TrimSpace(get("WEB_APP_URL"))
	if err := validateWebAppURL(production, web); err != nil {
		return fmt.Errorf("WEB_APP_URL: %w", err)
	}
	c.WebAppURL = web

	raw := strings.TrimSpace(get("MCP_ALLOWED_REDIRECT_URIS"))
	if raw == "" {
		raw = DefaultRedirectURIs
	}
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if err := validateRedirectURI(item); err != nil {
			return fmt.Errorf("MCP_ALLOWED_REDIRECT_URIS: %q: %w", item, err)
		}
		c.AllowedRedirectURIs = append(c.AllowedRedirectURIs, item)
	}
	if len(c.AllowedRedirectURIs) == 0 {
		return errors.New("MCP_ALLOWED_REDIRECT_URIS: nenhum redirect_uri válido")
	}

	c.DCROrphansPerIP = DefaultDCROrphansPerIP
	if raw := strings.TrimSpace(get("MCP_DCR_ORPHANS_PER_IP")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return errors.New("MCP_DCR_ORPHANS_PER_IP: deve ser um inteiro maior que zero")
		}
		c.DCROrphansPerIP = n
	}

	proxies := strings.TrimSpace(get("MCP_TRUSTED_PROXIES"))
	if proxies == "" {
		proxies = DefaultTrustedProxies
	}
	for _, item := range strings.Split(proxies, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, _, err := net.ParseCIDR(item); err != nil && net.ParseIP(item) == nil {
			return fmt.Errorf("MCP_TRUSTED_PROXIES: %q: CIDR ou IP inválido", item)
		}
		c.TrustedProxies = append(c.TrustedProxies, item)
	}
	return nil
}

func directoryURL(raw string) string {
	s := strings.TrimSpace(raw)
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return ""
	}
	return s
}

func validatePublicBaseURL(s string) error {
	if s == "" {
		return errors.New("obrigatória")
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return errors.New("URL inválida")
	}
	if u.Scheme != "https" {
		return errors.New("deve usar https")
	}
	if p := u.Port(); p != "" && p != "443" {
		return errors.New("deve usar a porta 443")
	}
	if u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || strings.HasSuffix(s, "/") {
		return errors.New("deve ser só a origem, sem barra final, path, query ou fragmento")
	}
	return nil
}

func validateWebAppURL(production bool, s string) error {
	if s == "" {
		return errors.New("obrigatória")
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return errors.New("URL inválida")
	}
	if u.Scheme != "https" && (u.Scheme != "http" || production) {
		return errors.New("deve usar https")
	}
	if u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || strings.HasSuffix(s, "/") {
		return errors.New("deve ser só a origem, sem barra final, path, query ou fragmento")
	}
	return nil
}

func isLoopbackHost(h string) bool {
	return h == "localhost" || h == "127.0.0.1" || h == "[::1]" || h == "::1"
}

func validateRedirectURI(s string) error {
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return errors.New("URI absoluta inválida")
	}
	if u.Fragment != "" {
		return errors.New("não pode ter fragmento")
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !isLoopbackHost(u.Hostname())) {
		return errors.New("deve usar https (ou http em loopback)")
	}
	return nil
}

func redirectMatches(registered, given string) bool {
	if registered == given {
		return true
	}
	r, err1 := url.Parse(registered)
	g, err2 := url.Parse(given)
	if err1 != nil || err2 != nil {
		return false
	}
	if r.Scheme != "http" || g.Scheme != "http" || !isLoopbackHost(r.Hostname()) {
		return false
	}
	return r.Hostname() == g.Hostname() && r.EscapedPath() == g.EscapedPath() && r.RawQuery == g.RawQuery
}

func redirectAllowed(allowed []string, uri string) bool {
	for _, a := range allowed {
		if redirectMatches(a, uri) {
			return true
		}
	}
	return false
}
