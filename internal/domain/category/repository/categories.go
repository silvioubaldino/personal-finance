package repository

import (
	"context"

	"personal-finance/internal/domain"
	"personal-finance/internal/model"
	"personal-finance/internal/plataform/authentication"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const DefaultIDCategory = "default_category_id"

type Repository interface {
	FindAll(ctx context.Context) ([]model.Category, error)
}

type PgRepository struct {
	Gorm *gorm.DB
}

func NewPgRepository(gorm *gorm.DB) Repository {
	return PgRepository{Gorm: gorm}
}

func (p PgRepository) FindAll(ctx context.Context) ([]model.Category, error) {
	userID := ctx.Value(authentication.UserID).(string)
	var categories []model.Category
	result := p.Gorm.Where("categories.user_id IN(?,?)", userID, DefaultIDCategory).
		Where("categories.id NOT IN (?, ?)",
			uuid.MustParse(domain.InternalTransferOutCategoryID),
			uuid.MustParse(domain.InternalTransferInCategoryID)).
		Preload("SubCategories",
			p.Gorm.Where(`"sub_categories"."user_id" IN(?,?)`, userID, DefaultIDCategory)).
		Order("categories.description").
		Find(&categories)
	if err := result.Error; err != nil {
		return []model.Category{}, err
	}
	return categories, nil
}
