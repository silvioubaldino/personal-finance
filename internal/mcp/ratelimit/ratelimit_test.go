package ratelimit_test

import (
	"testing"
	"time"

	"personal-finance/internal/mcp/ratelimit"

	"github.com/stretchr/testify/assert"
)

func TestLimiter_Check(t *testing.T) {
	type (
		input struct {
			limit  int
			hits   int
			offset time.Duration
			key    string
		}
		expected struct {
			allowed    bool
			retryAfter time.Duration
		}
	)

	base := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should allow when hits are below the limit": {
			input:    input{limit: 3, hits: 2, key: "a", offset: 0},
			expected: expected{allowed: true, retryAfter: 0},
		},
		"should block with the time left when the limit is reached": {
			input:    input{limit: 3, hits: 3, key: "a", offset: 20 * time.Second},
			expected: expected{allowed: false, retryAfter: 40 * time.Second},
		},
		"should allow again when the window has passed": {
			input:    input{limit: 3, hits: 3, key: "a", offset: 61 * time.Second},
			expected: expected{allowed: true, retryAfter: 0},
		},
		"should not share the budget between keys": {
			input:    input{limit: 3, hits: 3, key: "b", offset: 0},
			expected: expected{allowed: true, retryAfter: 0},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			limiter := ratelimit.New[string](tc.input.limit, time.Minute)
			for i := 0; i < tc.input.hits; i++ {
				limiter.Allow("a", base)
			}

			// Act
			allowed, retryAfter := limiter.Check(tc.input.key, base.Add(tc.input.offset))

			// Assert
			assert.Equal(t, tc.expected.allowed, allowed)
			assert.Equal(t, tc.expected.retryAfter, retryAfter)
		})
	}
}

func TestLimiter_Allow_ManyKeysAreSwept(t *testing.T) {
	// Arrange
	limiter := ratelimit.New[int](1, time.Minute)
	base := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 3000; i++ {
		limiter.Allow(i, base)
	}

	// Act
	allowed := limiter.Allow(1, base.Add(2*time.Minute))

	// Assert
	assert.True(t, allowed)
}
