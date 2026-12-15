package authentication

import (
	"testing"
	"time"

	"firebase.google.com/go/v4/auth"
	"github.com/stretchr/testify/assert"
)

func TestAuthTimeFromToken(t *testing.T) {
	type (
		input struct {
			token *auth.Token
		}
		expected struct {
			authTime time.Time
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should return the auth_time of the token": {
			input:    input{token: &auth.Token{AuthTime: 1765800000}},
			expected: expected{authTime: time.Unix(1765800000, 0)},
		},
		"should return the zero time when the token has no auth_time": {
			input:    input{token: &auth.Token{}},
			expected: expected{authTime: time.Time{}},
		},
		"should return the zero time when the token is nil": {
			input:    input{token: nil},
			expected: expected{authTime: time.Time{}},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Act
			authTime := authTimeFromToken(tc.input.token)

			// Assert
			assert.True(t, tc.expected.authTime.Equal(authTime))
		})
	}
}
