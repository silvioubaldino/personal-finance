package mcp

import (
	"fmt"
	"math"
	"strings"
	"time"
)

type Change struct {
	Label  string  `json:"label"`
	Before *string `json:"before" jsonschema:"valor anterior já formatado; null = criado agora"`
	After  *string `json:"after" jsonschema:"valor novo já formatado; null = removido"`
}

func strp(s string) *string { return &s }

func newChange(label, before, after string) Change {
	return Change{Label: label, Before: strp(before), After: strp(after)}
}

func createdChange(label, after string) Change {
	return Change{Label: label, After: strp(after)}
}

func brDate(iso string) string {
	t, err := time.Parse(dateLayout, iso)
	if err != nil {
		return iso
	}
	return t.Format("02/01/2006")
}

func kindWord(isIncome bool) string {
	if isIncome {
		return "receita"
	}
	return "despesa"
}

func kindLabel(isIncome bool) string {
	if isIncome {
		return "Receita"
	}
	return "Despesa"
}

func paidWord(paid bool) string {
	if paid {
		return "paga"
	}
	return "pendente"
}

func paidLabel(paid bool) string {
	if paid {
		return "Paga"
	}
	return "Pendente"
}

func categoryLabel(category, sub string) string {
	if sub == "" {
		return category
	}
	return category + " › " + sub
}

func installmentText(n int, per, total float64) string {
	return fmt.Sprintf("%dx de %s (total %s)", n, brl(per), brl(total))
}

func isCents(v float64) bool {
	return math.Abs(v*100-math.Round(v*100)) < 1e-6
}

func itemPrefix(i, n int, label string) string {
	if n <= 1 {
		return label
	}
	return fmt.Sprintf("%d. %s", i+1, label)
}

func joinSentences(parts []string) string {
	return strings.Join(parts, "; ")
}

func samePrice(a, b float64) bool { return math.Abs(a-b) < 0.005 }
