package domain_test

import (
	"testing"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/domain/money"

	"github.com/stretchr/testify/assert"
)

func TestComputeIdempotencyHash_Golden(t *testing.T) {
	date := time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)

	tests := map[string]struct {
		amount      money.Cents
		description string
		ordinal     int
		expected    string
	}{
		"negative":                {amount: -4590, description: "Uber *Trip", ordinal: 1, expected: "bee49a4ab73c17a3de8936bd7751e66c3738a5361320fd20e75d938d4cdb4bf9"},
		"positive with accent":    {amount: 336758, description: "PIX Recebido - João", ordinal: 1, expected: "893c69aa20b32839feae8e9e2e63b7396b95521f30ce6bf70bd93194fd9b662d"},
		"zero":                    {amount: 0, description: "Zero line", ordinal: 1, expected: "0ce7f374d7db55b68856fa6e4a98f9e470f5d602d4e31df784c65c4a8b9840a7"},
		"second ordinal":          {amount: -1000, description: "Mercado", ordinal: 2, expected: "25bf5fbd2085b6671958de3a656988ed474bd6048ddd4d7fe9f778ae2ced2c8e"},
		"cents below one real":    {amount: -5, description: "IOF", ordinal: 3, expected: "bb1a9d57897751bd36ac6333524b250620fd8bf90c14358497cfd133eaa9bdf5"},
		"large with high ordinal": {amount: 12345678999, description: "Big", ordinal: 12, expected: "7a084b45821eb80b92d20b8e6920bebe5fd981a5bb5432ccb0f58ee35b66df3a"},
		"one cent above one real": {amount: -101, description: "x", ordinal: 1, expected: "00fd7e2da66aaa523bd0dd2d71210b82a418a2b46090929219401de0bb051448"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := domain.ComputeIdempotencyHashWithOrdinal("user-1", "scope-1", date, tc.amount, tc.description, tc.ordinal)

			assert.Equal(t, tc.expected, got)
		})
	}
}
