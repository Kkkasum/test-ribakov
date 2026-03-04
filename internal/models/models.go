package models

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

type WithdrawalStatus string

const (
	StatusPending   WithdrawalStatus = "pending"
	StatusConfirmed WithdrawalStatus = "confirmed"
	StatusFailed    WithdrawalStatus = "failed"
)

type Withdrawal struct {
	ID             uuid.UUID        `json:"id"`
	UserID         uuid.UUID        `json:"user_id"`
	Amount         int64            `json:"amount"`
	Currency       string           `json:"currency"`
	Destination    string           `json:"destination"`
	IdempotencyKey string           `json:"-"`
	PayloadHash    string           `json:"-"`
	Status         WithdrawalStatus `json:"status"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
}

var (
	ErrNotFound            = errors.New("not found")
	ErrIdempotencyConflict = errors.New("idempotency key conflict: payload mismatch")
	ErrInsufficientBalance = errors.New("insufficient balance")

	ErrInvalidAmount   = errors.New("amount must be greater than 0")
	ErrInvalidCurrency = errors.New("currency must be USDT")
	ErrInvalidUserID   = errors.New("user_id must be UUID")
)
