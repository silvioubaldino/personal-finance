package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"personal-finance/internal/domain/category/service"
	"personal-finance/internal/model"
)

type handler struct {
	srv service.Service
}

func NewCategoryHandlers(r *gin.Engine, srv service.Service) {
	handler := handler{
		srv: srv,
	}

	r.GET("/categories", handler.FindAll())
}

func (h handler) FindAll() gin.HandlerFunc {
	return func(c *gin.Context) {
		categories, err := h.srv.FindAll(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusNotFound, err.Error())
			return
		}

		outputCategory := make([]model.CategoryOutput, len(categories))
		for i, category := range categories {
			outputCategory[i] = model.ToCategoryOutput(category)
		}
		c.JSON(http.StatusOK, outputCategory)
	}
}
