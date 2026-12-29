package service

import (
	"context"
	"fmt"

	"personal-finance/internal/domain/wallet/repository"
	"personal-finance/internal/model"

	"github.com/google/uuid"
)

type Service interface {
	FindAll(ctx context.Context) ([]model.Wallet, error)
	Update(ctx context.Context, id *uuid.UUID, wallet model.Wallet) (model.Wallet, error)
}

type service struct {
	repo repository.Repository
}

func NewWalletService(repo repository.Repository) Service {
	return service{
		repo: repo,
	}
}

func (s service) FindAll(ctx context.Context) ([]model.Wallet, error) {
	resultList, err := s.repo.FindAll(ctx)
	if err != nil {
		return []model.Wallet{}, fmt.Errorf("error to find wallets: %w", err)
	}
	return resultList, nil
}

func (s service) Update(ctx context.Context, id *uuid.UUID, wallet model.Wallet) (model.Wallet, error) {
	result, err := s.repo.Update(ctx, id, wallet)
	if err != nil {
		return model.Wallet{}, fmt.Errorf("error updating wallets: %w", err)
	}
	return result, nil
}
