package api

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"personal-finance/internal/domain/movement/service"
	"personal-finance/internal/model"
)

type handler struct {
	service service.Movement
}

func NewMovementHandlers(r *gin.Engine, srv service.Movement) {
	handler := handler{
		service: srv,
	}

	movementGroup := r.Group("/movements")

	movementGroup.POST("/simple", handler.AddSimple())
	movementGroup.POST("/:id/pay", handler.Pay())
	movementGroup.POST("/:id/pay/revert", handler.RevertPay())
	movementGroup.PUT("/:id", handler.Update())
	movementGroup.DELETE("/:id", handler.Delete())
}

func (h handler) AddSimple() gin.HandlerFunc {
	return func(c *gin.Context) {
		var movement model.Movement
		err := c.ShouldBindJSON(&movement)
		if err != nil {
			log.Printf("Error: %v", err)
			c.JSON(http.StatusBadRequest, err.Error())
			return
		}

		savedMovement, err := h.service.AddSimple(c.Request.Context(), movement)
		if err != nil {
			c.JSON(http.StatusInternalServerError, err.Error())
			return
		}

		c.JSON(http.StatusCreated, model.ToMovementOutput(&savedMovement))
	}
}

func (h handler) Pay() gin.HandlerFunc {
	return func(c *gin.Context) {
		idParam := c.Param("id")

		id, err := uuid.Parse(idParam)
		if err != nil {
			handlerError(c, model.BuildErrValidation(fmt.Sprintf("id must be valid: %s", idParam)))
		}

		var date time.Time
		if dateString := c.Query("date"); dateString != "" {
			date, err = time.Parse("2006-01-02", dateString)
		}

		paid, err := h.service.Pay(c.Request.Context(), id, date)
		if err != nil {
			log.Printf("Error: %v", err)
			c.JSON(http.StatusInternalServerError, err.Error())
			return
		}
		c.JSON(http.StatusOK, model.ToMovementOutput(&paid))
	}
}

func (h handler) RevertPay() gin.HandlerFunc {
	return func(c *gin.Context) {
		idParam := c.Param("id")

		id, err := uuid.Parse(idParam)
		if err != nil {
			handlerError(c, model.BuildErrValidation(fmt.Sprintf("id must be valid: %s", idParam)))
		}

		paid, err := h.service.RevertPay(c.Request.Context(), id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, err.Error())
			return
		}
		if err != nil {
			log.Printf("Error: %v", err)
			c.JSON(http.StatusInternalServerError, err.Error())
			return
		}
		c.JSON(http.StatusOK, paid)
	}
}

func (h handler) Update() gin.HandlerFunc {
	return func(c *gin.Context) {
		idParam := c.Param("id")

		id, err := uuid.Parse(idParam)
		if err != nil {
			handlerError(c, model.BuildErrValidation(fmt.Sprintf("id must be valid: %s", idParam)))
		}

		var transaction model.Movement
		err = c.ShouldBindJSON(&transaction)
		if err != nil {
			c.JSON(http.StatusBadRequest, err.Error())
			return
		}

		updatedMovement, err := h.service.Update(c.Request.Context(), id, transaction)
		if err != nil {
			c.JSON(http.StatusInternalServerError, err.Error())
			return
		}
		outputMovement := model.ToMovementOutput(&updatedMovement)
		c.JSON(http.StatusOK, outputMovement)
	}
}

func (h handler) Delete() gin.HandlerFunc {
	return func(c *gin.Context) {
		idParam := c.Param("id")

		id, err := uuid.Parse(idParam)
		if err != nil {
			handlerError(c, model.BuildErrValidation(fmt.Sprintf("id must be valid: %s", idParam)))
		}

		var date time.Time
		if dateString := c.Query("date"); dateString != "" {
			date, err = time.Parse("2006-01-02", dateString)
		}

		err = h.service.Delete(c.Request.Context(), id, date)
		if err != nil {
			c.JSON(http.StatusInternalServerError, err.Error())
			return
		}
		c.JSON(http.StatusNoContent, nil)
	}
}

func handlerError(c *gin.Context, err error) {
	var customError model.BusinessError
	if errors.As(err, &customError) {
		c.JSON(customError.HTTPCode, err.Error())
		return
	}
	c.JSON(http.StatusInternalServerError, model.BusinessError{Msg: "unexpected error"})
}
