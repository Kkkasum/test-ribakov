package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"ribakov/internal/models"
)

type Handler struct {
	service Service
}

type (
	Service interface {
		CreateWithdrawal(ctx context.Context, req *models.CreateWithdrawalRequest) (*models.Withdrawal, bool, error)
		GetWithdrawal(ctx context.Context, id string) (*models.Withdrawal, error)
		ConfirmWithdrawal(ctx context.Context, id string) (*models.Withdrawal, error)
	}
)

func New(service Service) *Handler {
	return &Handler{
		service: service,
	}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	rg.GET("/withdrawals/:id", h.Get)
	rg.POST("/withdrawals", h.Create)
	rg.POST("/withdrawals/:id/confirm", h.Confirm)
}

func (h *Handler) Create(c *gin.Context) {
	var req models.CreateWithdrawalRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid request body: " + err.Error()})
		return
	}

	w, isNew, err := h.service.CreateWithdrawal(c.Request.Context(), &req)
	if err != nil {
		abortError(c, err)
		return
	}

	status := http.StatusCreated
	if !isNew {
		status = http.StatusOK
	}

	c.JSON(status, w)
}

func (h *Handler) Get(c *gin.Context) {
	w, err := h.service.GetWithdrawal(c.Request.Context(), c.Param("id"))
	if err != nil {
		abortError(c, err)
		return
	}

	c.JSON(http.StatusOK, w)
}

func (h *Handler) Confirm(c *gin.Context) {
	w, err := h.service.ConfirmWithdrawal(c.Request.Context(), c.Param("id"))
	if err != nil {
		abortError(c, err)
		return
	}

	c.JSON(http.StatusOK, w)
}

func abortError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, models.ErrInvalidAmount),
		errors.Is(err, models.ErrInvalidCurrency),
		errors.Is(err, models.ErrInvalidUserID):
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: err.Error()})

	case errors.Is(err, models.ErrInsufficientBalance):
		c.JSON(http.StatusConflict, models.ErrorResponse{Error: "insufficient balance"})

	case errors.Is(err, models.ErrIdempotencyConflict):
		c.JSON(http.StatusUnprocessableEntity, models.ErrorResponse{Error: "idempotency key reused with different payload"})

	case errors.Is(err, models.ErrNotFound):
		c.JSON(http.StatusNotFound, models.ErrorResponse{Error: "not found"})

	default:
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "internal server error"})
	}
}
