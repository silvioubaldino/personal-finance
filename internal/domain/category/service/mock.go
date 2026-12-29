package service

import (
	"context"

	"github.com/stretchr/testify/mock"

	"personal-finance/internal/model"
)

type Mock struct {
	mock.Mock
}

func (s *Mock) FindAll(_ context.Context, userID string) ([]model.Category, error) {
	args := s.Called(userID)
	return args.Get(0).([]model.Category), args.Error(1)
}
