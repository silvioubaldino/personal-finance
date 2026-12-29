package repository_test

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"personal-finance/internal/domain/category/repository"
	"personal-finance/internal/model"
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
			UserID:      "userID",
			Color:       "#FFFFFF",
			DateCreate:  now,
			DateUpdate:  now,
		},
		{
			ID:          &uuid2,
			Description: "Casa",
			UserID:      "userID",
			Color:       "#000000",
			DateCreate:  now,
			DateUpdate:  now,
		},
		{
			ID:          &uuid3,
			Description: "Carro",
			UserID:      "userID",
			Color:       "#FF0000",
			DateCreate:  now,
			DateUpdate:  now,
		},
	}
)

func TestPgRepository_FindAll(t *testing.T) {
	tt := []struct {
		name               string
		expectedCategories []model.Category
		mockedErr          error
		expectedErr        error
		mockFunc           func() (*sql.DB, sqlmock.Sqlmock, error)
	}{
		{
			name:               "success",
			expectedCategories: categoriesMock,
			mockedErr:          nil,
			expectedErr:        nil,
			mockFunc: func() (*sql.DB, sqlmock.Sqlmock, error) {
				db, mock, err := sqlmock.New()
				require.NoError(t, err)
				mock.ExpectQuery(regexp.QuoteMeta(
					`SELECT * FROM "categories" WHERE user_id IN($1,$2)`)).
					WillReturnRows(sqlmock.NewRows([]string{"id", "description", "user_id", "color", "date_create", "date_update"}).
						AddRow(categoriesMock[0].ID, categoriesMock[0].Description, categoriesMock[0].UserID, categoriesMock[0].Color, categoriesMock[0].DateCreate, categoriesMock[0].DateUpdate).
						AddRow(categoriesMock[1].ID, categoriesMock[1].Description, categoriesMock[1].UserID, categoriesMock[1].Color, categoriesMock[1].DateCreate, categoriesMock[1].DateUpdate).
						AddRow(categoriesMock[2].ID, categoriesMock[2].Description, categoriesMock[2].UserID, categoriesMock[2].Color, categoriesMock[2].DateCreate, categoriesMock[2].DateUpdate))
				return db, mock, err
			},
		},
		{
			name:               "gorm error",
			expectedCategories: []model.Category{},
			mockedErr:          errors.New("gorm error"),
			expectedErr:        errors.New("gorm error"),
			mockFunc: func() (*sql.DB, sqlmock.Sqlmock, error) {
				db, mock, err := sqlmock.New()
				require.NoError(t, err)
				mock.ExpectQuery(regexp.QuoteMeta(
					`SELECT * FROM "categories`)).
					WillReturnError(errors.New("gorm error"))
				return db, mock, err
			},
		},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			db, _, err := tc.mockFunc()
			require.NoError(t, err)
			gormDB, err := gorm.Open(postgres.New(postgres.Config{
				Conn: db,
			}), &gorm.Config{SkipDefaultTransaction: true})
			require.NoError(t, err)
			repo := repository.NewPgRepository(gormDB)

			result, err := repo.FindAll(context.Background())
			require.Equal(t, tc.expectedErr, err)
			require.Equal(t, tc.expectedCategories, result)
		})
	}
}
