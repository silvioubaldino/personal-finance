package app_test

import (
	"context"

	"firebase.google.com/go/v4/auth"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/mock"
)

type MockAuthenticator struct {
	mock.Mock
}

func (m *MockAuthenticator) Authenticate() gin.HandlerFunc {
	args := m.Called()
	return args.Get(0).(gin.HandlerFunc)
}

func (m *MockAuthenticator) DeleteUser(_ context.Context, userID string) error {
	args := m.Called(userID)
	return args.Error(0)
}

func (m *MockAuthenticator) AuthClient() *auth.Client {
	args := m.Called()
	return args.Get(0).(*auth.Client)
}
