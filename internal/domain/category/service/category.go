package service

import (
	"context"
	"fmt"

	"personal-finance/internal/domain/category/repository"
	"personal-finance/internal/model"
)

type Service interface {
	FindAll(ctx context.Context) ([]model.Category, error)
}

type service struct {
	repo repository.Repository
}

func NewCategoryService(repo repository.Repository) Service {
	return service{
		repo: repo,
	}
}

func (s service) FindAll(ctx context.Context) ([]model.Category, error) {
	resultList, err := s.repo.FindAll(ctx)
	if err != nil {
		return []model.Category{}, fmt.Errorf("error to find categories: %w", err)
	}
	return resultList, nil
}
