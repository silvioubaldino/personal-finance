package mcp

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxDescription é o teto de texto livre vindo dos dados (AYD-008 §2).
const MaxDescription = 200

var (
	mdImage = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	mdLink  = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
)

// Sanitize limpa texto não confiável vindo dos dados antes de entregá-lo ao modelo:
// remove controles, bidi, zero-width e Unicode Tags; neutraliza imagem/link markdown;
// trunca em max runas. A mesma limpeza vale na entrada das escritas (F2).
func Sanitize(s string, max int) string {
	s = mdImage.ReplaceAllString(s, "$1")
	s = mdLink.ReplaceAllString(s, "$1")
	var b strings.Builder
	for _, r := range s {
		if dropRune(r) {
			continue
		}
		if r == '\n' || r == '\r' || r == '\t' {
			r = ' '
		}
		b.WriteRune(r)
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	if max > 0 && utf8.RuneCountInString(out) > max {
		out = string([]rune(out)[:max-1]) + "…"
	}
	return out
}

func dropRune(r rune) bool {
	switch {
	case r == '\n' || r == '\r' || r == '\t':
		return false
	case unicode.IsControl(r):
		return true
	case r >= 0x200B && r <= 0x200F, // zero-width + LRM/RLM
		r >= 0x202A && r <= 0x202E,   // bidi embeddings/overrides
		r >= 0x2060 && r <= 0x2069,   // word joiner, invisible ops, bidi isolates
		r == 0xFEFF,                  // BOM / ZWNBSP
		r >= 0xE0000 && r <= 0xE007F: // Unicode Tags
		return true
	}
	return false
}
