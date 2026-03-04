package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"ribakov/internal/models"
	"ribakov/internal/repo"
)

type Service struct {
	repo *repo.Repo
	log  *slog.Logger
}

func New(repo *repo.Repo, log *slog.Logger) *Service {
	return &Service{
		repo: repo,
		log:  log,
	}
}

// CreateWithdrawal errors: models.ErrInvalidAmount, models.ErrInvalidCurrency, models.ErrInvalidUserID, models.ErrInsufficientBalance, models.ErrIdempotencyConflict
func (s *Service) CreateWithdrawal(ctx context.Context, req *models.CreateWithdrawalRequest) (*models.Withdrawal, bool, error) {
	if req.Amount <= 0 {
		return nil, false, models.ErrInvalidAmount
	}

	if req.Currency != "USDT" {
		return nil, false, models.ErrInvalidCurrency
	}

	userID, err := uuid.Parse(req.UserID)
	if err != nil {
		return nil, false, models.ErrInvalidUserID
	}

	payloadHash := computeHash(req.UserID, fmt.Sprintf("%d", req.Amount), req.Currency, req.Destination)

	w, isNew, err := s.repo.CreateWithdrawal(
		ctx, userID, req.Amount,
		req.Currency, req.Destination, req.IdempotencyKey, payloadHash,
	)
	if err != nil {
		switch {
		case errors.Is(err, models.ErrInsufficientBalance):
			s.log.WarnContext(ctx, "withdrawal failed: insufficient balance",
				"user_id", req.UserID, "amount", req.Amount)
		case errors.Is(err, models.ErrIdempotencyConflict):
			s.log.WarnContext(ctx, "withdrawal failed: idempotency conflict",
				"idempotency_key", req.IdempotencyKey)
		default:
			s.log.ErrorContext(ctx, "withdrawal failed", "error", err)
		}
		return nil, false, err
	}

	if isNew {
		s.log.InfoContext(ctx, "withdrawal created",
			"withdrawal_id", w.ID,
			"user_id", w.UserID,
			"amount", w.Amount,
		)
	} else {
		s.log.InfoContext(ctx, "withdrawal idempotent hit",
			"withdrawal_id", w.ID,
			"idempotency_key", req.IdempotencyKey,
		)
	}

	return w, isNew, nil
}

// GetWithdrawal errors: models.ErrNotFound
func (s *Service) GetWithdrawal(ctx context.Context, withdrawalID string) (*models.Withdrawal, error) {
	id, err := uuid.Parse(withdrawalID)
	if err != nil {
		return nil, models.ErrNotFound
	}

	w, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	s.log.InfoContext(ctx, "withdrawal got", "withdrawal_id", w.ID, "user_id", w.UserID)

	return w, nil
}

// ConfirmWithdrawal errors: models.ErrNotFound
func (s *Service) ConfirmWithdrawal(ctx context.Context, rawID string) (*models.Withdrawal, error) {
	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil, models.ErrNotFound
	}

	w, err := s.repo.ConfirmWithdrawal(ctx, id)
	if err != nil {
		return nil, err
	}

	s.log.InfoContext(ctx, "withdrawal confirmed", "withdrawal_id", w.ID, "user_id", w.UserID)

	return w, nil
}

// computeHash computes hash for withdrawal from (user_id|amount|currency|destination)
func computeHash(parts ...string) string {
	h := sha256.New()
	for i, p := range parts {
		if i > 0 {
			h.Write([]byte("|"))
		}
		h.Write([]byte(p))
	}
	return hex.EncodeToString(h.Sum(nil))
}
