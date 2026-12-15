package oauth_test

import (
	"testing"

	"personal-finance/internal/mcp/oauth"

	"github.com/stretchr/testify/assert"
)

func TestConfig_OriginAllowed(t *testing.T) {
	type (
		input struct {
			webAppURL string
			origin    string
		}
		expected struct {
			allowed bool
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should allow claude.ai":                       {input: input{webAppURL: "https://app.test", origin: "https://claude.ai"}, expected: expected{allowed: true}},
		"should allow claude.com":                      {input: input{webAppURL: "https://app.test", origin: "https://claude.com"}, expected: expected{allowed: true}},
		"should allow chatgpt.com":                     {input: input{webAppURL: "https://app.test", origin: "https://chatgpt.com"}, expected: expected{allowed: true}},
		"should allow the web app origin":              {input: input{webAppURL: "https://app.test", origin: "https://app.test"}, expected: expected{allowed: true}},
		"should reject an unknown origin":              {input: input{webAppURL: "https://app.test", origin: "https://evil.example"}, expected: expected{allowed: false}},
		"should reject a lookalike subdomain":          {input: input{webAppURL: "https://app.test", origin: "https://claude.ai.evil.example"}, expected: expected{allowed: false}},
		"should reject the null origin":                {input: input{webAppURL: "https://app.test", origin: "null"}, expected: expected{allowed: false}},
		"should reject http for an allowlisted host":   {input: input{webAppURL: "https://app.test", origin: "http://claude.ai"}, expected: expected{allowed: false}},
		"should reject empty origin against empty web": {input: input{webAppURL: "", origin: ""}, expected: expected{allowed: false}},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			cfg := oauth.Config{WebAppURL: tc.input.webAppURL}

			// Act
			allowed := cfg.OriginAllowed(tc.input.origin)

			// Assert
			assert.Equal(t, tc.expected.allowed, allowed)
		})
	}
}

func TestLoadConfig_TrustedProxies(t *testing.T) {
	type (
		input struct {
			proxies string
		}
		expected struct {
			proxies []string
			err     error
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should default to the Cloud Run internal range and loopback": {
			input:    input{proxies: ""},
			expected: expected{proxies: []string{"169.254.0.0/16", "127.0.0.1/32", "::1/128"}},
		},
		"should accept CIDRs and plain IPs": {
			input:    input{proxies: "10.0.0.0/8, 192.168.1.1"},
			expected: expected{proxies: []string{"10.0.0.0/8", "192.168.1.1"}},
		},
		"should reject an invalid entry": {
			input:    input{proxies: "not-an-ip"},
			expected: expected{err: oauth.ErrInvalidConfig},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			env := map[string]string{
				"MCP_PUBLIC_BASE_URL": "https://mcp.test",
				"WEB_APP_URL":         "https://app.test",
				"MCP_TRUSTED_PROXIES": tc.input.proxies,
			}

			// Act
			cfg, err := oauth.LoadConfig(true, func(k string) string { return env[k] })

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.proxies, cfg.TrustedProxies)
		})
	}
}

func TestLoadConfig_DCROrphansPerIP(t *testing.T) {
	type (
		input struct {
			value string
		}
		expected struct {
			limit int
			err   error
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should default to 20":         {input: input{value: ""}, expected: expected{limit: 20}},
		"should accept a custom value": {input: input{value: "5"}, expected: expected{limit: 5}},
		"should reject zero":           {input: input{value: "0"}, expected: expected{limit: 20, err: oauth.ErrInvalidConfig}},
		"should reject a non-number":   {input: input{value: "muitos"}, expected: expected{limit: 20, err: oauth.ErrInvalidConfig}},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			env := map[string]string{
				"MCP_PUBLIC_BASE_URL":    "https://mcp.test",
				"WEB_APP_URL":            "https://app.test",
				"MCP_DCR_ORPHANS_PER_IP": tc.input.value,
			}

			// Act
			cfg, err := oauth.LoadConfig(true, func(k string) string { return env[k] })

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.limit, cfg.DCROrphansPerIP)
		})
	}
}

func TestLoadConfig_DirectoryURLs(t *testing.T) {
	type (
		input struct {
			value string
		}
		expected struct {
			url string
			err error
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should accept an absolute https URL":   {input: input{value: "https://claude.ai/directory/personal-finance"}, expected: expected{url: "https://claude.ai/directory/personal-finance"}},
		"should trim surrounding spaces":        {input: input{value: "  https://chatgpt.com/apps/pf  "}, expected: expected{url: "https://chatgpt.com/apps/pf"}},
		"should be empty when absent":           {input: input{value: ""}, expected: expected{url: ""}},
		"should be empty when only spaces":      {input: input{value: "   "}, expected: expected{url: ""}},
		"should drop a non-https URL":           {input: input{value: "http://claude.ai/directory/pf"}, expected: expected{url: ""}},
		"should drop a relative URL":            {input: input{value: "/directory/pf"}, expected: expected{url: ""}},
		"should drop an https URL without host": {input: input{value: "https://"}, expected: expected{url: ""}},
		"should drop a malformed URL":           {input: input{value: "https://exa mple.com/%zz"}, expected: expected{url: ""}},
		"should drop a URL with credentials":    {input: input{value: "https://user:pass@claude.ai/pf"}, expected: expected{url: ""}},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			env := map[string]string{
				"MCP_PUBLIC_BASE_URL":       "https://mcp.test",
				"WEB_APP_URL":               "https://app.test",
				"MCP_DIRECTORY_URL_CLAUDE":  tc.input.value,
				"MCP_DIRECTORY_URL_CHATGPT": tc.input.value,
			}

			// Act
			cfg, err := oauth.LoadConfig(true, func(k string) string { return env[k] })

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.url, cfg.DirectoryURLClaude)
			assert.Equal(t, tc.expected.url, cfg.DirectoryURLChatGPT)
		})
	}
}

func TestLoadConnectInfoConfig(t *testing.T) {
	type (
		input struct {
			env map[string]string
		}
		expected struct {
			cfg oauth.Config
			err error
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should load the public base url and the directories": {
			input: input{env: map[string]string{
				"MCP_PUBLIC_BASE_URL":       "https://mcp.test",
				"MCP_DIRECTORY_URL_CLAUDE":  "https://claude.ai/directory/pf",
				"MCP_DIRECTORY_URL_CHATGPT": "http://chatgpt.com/apps/pf",
			}},
			expected: expected{cfg: oauth.Config{
				PublicBaseURL:      "https://mcp.test",
				DirectoryURLClaude: "https://claude.ai/directory/pf",
			}},
		},
		"should ignore the MCP server vars even when invalid": {
			input: input{env: map[string]string{
				"MCP_PUBLIC_BASE_URL":       "https://mcp.test",
				"WEB_APP_URL":               "",
				"MCP_ALLOWED_REDIRECT_URIS": "ftp://evil.example",
				"MCP_TRUSTED_PROXIES":       "not-an-ip",
				"MCP_DCR_ORPHANS_PER_IP":    "0",
			}},
			expected: expected{cfg: oauth.Config{PublicBaseURL: "https://mcp.test"}},
		},
		"should fail when the public base url is missing": {
			input:    input{env: map[string]string{"MCP_DIRECTORY_URL_CLAUDE": "https://claude.ai/directory/pf"}},
			expected: expected{err: oauth.ErrInvalidConfig},
		},
		"should fail when the public base url is not https": {
			input:    input{env: map[string]string{"MCP_PUBLIC_BASE_URL": "http://mcp.test"}},
			expected: expected{err: oauth.ErrInvalidConfig},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			get := func(k string) string { return tc.input.env[k] }

			// Act
			cfg, err := oauth.LoadConnectInfoConfig(get)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.cfg, cfg)
		})
	}
}
