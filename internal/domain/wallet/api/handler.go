package api

import (
	"net/http"

	"personal-finance/internal/domain/wallet/service"
	"personal-finance/internal/model"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type handler struct {
	srv service.Service
}

func NewWalletHandlers(r *gin.Engine, srv service.Service) {
	handler := handler{srv: srv}

	r.GET("/wallets", handler.FindAll())
	r.PUT("/wallets/:id", handler.Update())
}

func (h handler) FindAll() gin.HandlerFunc {
	return func(c *gin.Context) {
		wallets, err := h.srv.FindAll(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusNotFound, err.Error())
			return
		}

		outputWallet := make([]model.WalletOutput, len(wallets))
		for i, wallet := range wallets {
			outputWallet[i] = model.ToWalletOutput(wallet)
		}
		c.JSON(http.StatusOK, outputWallet)
	}
}

func (h handler) Update() gin.HandlerFunc {
	return func(c *gin.Context) {
		idString := c.Param("id")
		id, err := uuid.Parse(idString)
		if err != nil {
			c.JSON(http.StatusBadRequest, err.Error())
			return
		}

		var wallet model.Wallet
		err = c.ShouldBindJSON(&wallet)
		if err != nil {
			c.JSON(http.StatusBadRequest, err.Error())
			return
		}

		updatedCateg, err := h.srv.Update(c.Request.Context(), &id, wallet)
		if err != nil {
			c.JSON(http.StatusInternalServerError, err.Error())
			return
		}
		c.JSON(http.StatusOK, model.ToWalletOutput(updatedCateg))
	}
}
