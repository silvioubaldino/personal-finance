package repository

import (
	"context"

	"personal-finance/internal/domain/category/repository"
	"personal-finance/internal/model"
	"personal-finance/internal/plataform/authentication"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository interface {
	FindByID(ctx context.Context, id uuid.UUID) (model.SubCategory, error)
}

type PgRepository struct {
	Gorm *gorm.DB
}

func NewPgRepository(gorm *gorm.DB) Repository {
	return PgRepository{Gorm: gorm}
}

func (p PgRepository) FindByID(ctx context.Context, id uuid.UUID) (model.SubCategory, error) {
	userID := ctx.Value(authentication.UserID).(string)
	var subCategory model.SubCategory
	result := p.Gorm.Where("user_id IN(?,?)", userID, repository.DefaultIDCategory).
		First(&subCategory, id)
	if err := result.Error; err != nil {
		return model.SubCategory{}, err
	}
	return subCategory, nil
}
