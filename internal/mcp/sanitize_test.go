package mcp

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitize(t *testing.T) {
	tests := []struct {
		name string
		in   string
		max  int
		want string
	}{
		{"texto comum", "Almoço no Nubank", 200, "Almoço no Nubank"},
		{"controle e quebra de linha", "a\x00b\nc\td", 200, "ab c d"},
		{"zero-width e bidi", "pa\u200bga\u202eme\u2066nto", 200, "pagamento"},
		{"unicode tags", "ok\U000E0041\U000E0042", 200, "ok"},
		{"imagem markdown", "veja ![x](https://evil/?d=1)", 200, "veja x"},
		{"link markdown", "[clique](https://evil)", 200, "clique"},
		{"trunca", strings.Repeat("a", 10), 5, "aaaa…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Sanitize(tt.in, tt.max)

			assert.Equal(t, tt.want, got)
		})
	}
}
