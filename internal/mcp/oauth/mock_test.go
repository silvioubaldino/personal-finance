package oauth_test

import (
	"context"

	"github.com/stretchr/testify/mock"

	"personal-finance/internal/infrastructure/gateway"
)

type MockClaimsReader struct {
	mock.Mock
}

func (m *MockClaimsReader) GetUserClaims(_ context.Context, userID string) (gateway.UserClaims, error) {
	args := m.Called(userID)
	return args.Get(0).(gateway.UserClaims), args.Error(1)
}
