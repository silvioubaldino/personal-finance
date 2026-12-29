package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"personal-finance/internal/model"
)

type Mock struct {
	mock.Mock
}

func (s *Mock) FindAll(_ context.Context) ([]model.Wallet, error) {
	args := s.Called()
	return args.Get(0).([]model.Wallet), args.Error(1)
}

func (s *Mock) Update(_ context.Context, id *uuid.UUID, wallet model.Wallet) (model.Wallet, error) {
	args := s.Called(id, wallet)
	return args.Get(0).(model.Wallet), args.Error(1)
}
