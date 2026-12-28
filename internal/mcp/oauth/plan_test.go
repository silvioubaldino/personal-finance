package oauth_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"personal-finance/internal/infrastructure/gateway"
	"personal-finance/internal/mcp/oauth"
	"personal-finance/internal/plataform/authentication"
)

func TestPlans_Plan(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	plus := gateway.UserClaims{Plan: authentication.PlanPlus}
	free := gateway.UserClaims{Plan: authentication.PlanFree}

	type (
		input struct {
			userID  string
			elapsed time.Duration
		}
		expected struct {
			first  authentication.Plan
			second authentication.Plan
		}
	)

	tests := map[string]struct {
		// input
		input input
		// mocks
		mockSetup func(reader *MockClaimsReader)
		// expected
		expected expected
	}{
		"should return plus when the claim is plus without expiration": {
			input: input{userID: "uid"},
			mockSetup: func(reader *MockClaimsReader) {
				reader.On("GetUserClaims", "uid").Return(plus, nil).Once()
			},
			expected: expected{first: authentication.PlanPlus, second: authentication.PlanPlus},
		},
		"should return free when the claim is free": {
			input: input{userID: "uid"},
			mockSetup: func(reader *MockClaimsReader) {
				reader.On("GetUserClaims", "uid").Return(free, nil).Once()
			},
			expected: expected{first: authentication.PlanFree, second: authentication.PlanFree},
		},
		"should return free when the paid period expires while cached": {
			input: input{userID: "uid", elapsed: 30 * time.Second},
			mockSetup: func(reader *MockClaimsReader) {
				reader.On("GetUserClaims", "uid").
					Return(gateway.UserClaims{Plan: authentication.PlanPlus, PlanExpiresAt: now.Unix() + 10}, nil).Once()
			},
			expected: expected{first: authentication.PlanPlus, second: authentication.PlanFree},
		},
		"should read the claim again after the cache expires": {
			input: input{userID: "uid", elapsed: time.Minute},
			mockSetup: func(reader *MockClaimsReader) {
				reader.On("GetUserClaims", "uid").Return(free, nil).Once()
				reader.On("GetUserClaims", "uid").Return(plus, nil).Once()
			},
			expected: expected{first: authentication.PlanFree, second: authentication.PlanPlus},
		},
		"should keep the last known plan when the lookup fails": {
			input: input{userID: "uid", elapsed: time.Minute},
			mockSetup: func(reader *MockClaimsReader) {
				reader.On("GetUserClaims", "uid").Return(plus, nil).Once()
				reader.On("GetUserClaims", "uid").Return(gateway.UserClaims{}, assert.AnError).Once()
			},
			expected: expected{first: authentication.PlanPlus, second: authentication.PlanPlus},
		},
		"should return free when the lookup fails and nothing is cached": {
			input: input{userID: "uid"},
			mockSetup: func(reader *MockClaimsReader) {
				reader.On("GetUserClaims", "uid").Return(gateway.UserClaims{}, assert.AnError).Twice()
			},
			expected: expected{first: authentication.PlanFree, second: authentication.PlanFree},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				reader = &MockClaimsReader{}
				clock  = now
				plans  = oauth.NewPlans(reader, func() time.Time { return clock })
			)
			defer reader.AssertExpectations(t)
			tc.mockSetup(reader)

			// Act
			first := plans.Plan(context.Background(), tc.input.userID)
			clock = clock.Add(tc.input.elapsed)
			second := plans.Plan(context.Background(), tc.input.userID)

			// Assert
			assert.Equal(t, tc.expected.first, first)
			assert.Equal(t, tc.expected.second, second)
		})
	}
}
