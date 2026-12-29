package service_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"personal-finance/internal/domain/category/repository"
	"personal-finance/internal/domain/category/service"

	"personal-finance/internal/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	now   = time.Now()
	uuid1 = uuid.New()
	uuid2 = uuid.New()
	uuid3 = uuid.New()

	categoriesMock = []model.Category{
		{
			ID:          &uuid1,
			Description: "Alimentacao",
			DateCreate:  now,
			DateUpdate:  now,
		},
		{
			ID:          &uuid2,
			Description: "Casa",
			DateCreate:  now,
			DateUpdate:  now,
		},
		{
			ID:          &uuid3,
			Description: "Carro",
			DateCreate:  now,
			DateUpdate:  now,
		},
	}
)

func TestService_FindAll(t *testing.T) {
	tt := []struct {
		name               string
		expectedCategories []model.Category
		mockedError        error
		expectedErr        error
	}{
		{
			name:               "Success",
			expectedCategories: categoriesMock,
			mockedError:        nil,
			expectedErr:        nil,
		},
		{
			name:               "no cars found",
			expectedCategories: []model.Category{},
			mockedError:        errors.New("repository error"),
			expectedErr:        fmt.Errorf("error to find categories: %w", errors.New("repository error")),
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			repoMock := repository.Mock{}
			repoMock.On("FindAll").
				Return(tc.expectedCategories, tc.mockedError)
			svc := service.NewCategoryService(&repoMock)

			result, err := svc.FindAll(context.Background())
			require.Equal(t, tc.expectedErr, err)
			require.Equal(t, tc.expectedCategories, result)
		})
	}
}
