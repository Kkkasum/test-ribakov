package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"ribakov/internal/models"
)

const pgUniqueViolation = "23505"
const pgCheckViolation = "23514"

type Repo struct {
	db *sql.DB
}

func New(db *sql.DB) *Repo {
	return &Repo{
		db: db,
	}
}

func (r *Repo) GetByID(ctx context.Context, id uuid.UUID) (*models.Withdrawal, error) {
	const q = `
		SELECT id, user_id, amount, currency, destination,
		       idempotency_key, payload_hash, status, created_at, updated_at
		FROM withdrawals
		WHERE id = $1
	`

	row := r.db.QueryRowContext(ctx, q, id)
	w, err := scanWithdrawal(row)
	if err != nil {
		return nil, err
	}

	return w, nil
}

func (r *Repo) CreateWithdrawal(
	ctx context.Context,
	userID uuid.UUID,
	amount int64,
	currency, destination, idempotencyKey, payloadHash string,
) (*models.Withdrawal, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, fmt.Errorf("failed to begin tx: %w", err)
	}
	defer tx.Rollback()

	// Idempotency check
	existing, err := getByIdempotencyKeyTx(ctx, tx, idempotencyKey)
	if err != nil {
		return nil, false, fmt.Errorf("failed to get by idempotency key: %w", err)
	}
	if existing != nil {
		if existing.PayloadHash != payloadHash {
			return nil, false, models.ErrIdempotencyConflict
		}
		return existing, false, nil
	}

	// Lock user
	var balance int64
	err = tx.QueryRowContext(ctx,
		`SELECT balance FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	).Scan(&balance)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, models.ErrNotFound
	}
	if err != nil {
		return nil, false, fmt.Errorf("failed to lock user: %w", err)
	}

	if balance < amount {
		return nil, false, models.ErrInsufficientBalance
	}

	// Deduct balance
	_, err = tx.ExecContext(ctx,
		`UPDATE users SET balance = balance - $1 WHERE id = $2`,
		amount, userID,
	)
	if err != nil {
		if isPgError(err, pgCheckViolation) {
			return nil, false, models.ErrInsufficientBalance
		}
		return nil, false, fmt.Errorf("failed to deduct balance: %w", err)
	}

	// Insert withdrawal
	const insertW = `
		INSERT INTO withdrawals
		    (user_id, amount, currency, destination, idempotency_key, payload_hash, status)
		VALUES ($1, $2, $3, $4, $5, $6, 'pending')
		RETURNING id, user_id, amount, currency, destination,
		          idempotency_key, payload_hash, status, created_at, updated_at
	`

	row := tx.QueryRowContext(ctx, insertW,
		userID, amount, currency, destination, idempotencyKey, payloadHash)

	w, err := scanWithdrawal(row)
	if err != nil {
		if isPgError(err, pgUniqueViolation) {
			_ = tx.Rollback()
			existing, errGet := r.getByIdempotencyKeyNoTx(ctx, idempotencyKey)
			if errGet != nil {
				return nil, false, errGet
			}
			if existing == nil {
				return nil, false, fmt.Errorf("unexpected state after unique conflict")
			}
			if existing.PayloadHash != payloadHash {
				return nil, false, models.ErrIdempotencyConflict
			}
			return existing, false, nil
		}
		return nil, false, fmt.Errorf("failed to insert withdrawal: %w", err)
	}

	// Ledger debit entry
	_, err = tx.ExecContext(ctx,
		`INSERT INTO ledger_entries (user_id, withdrawal_id, amount)
		 VALUES ($1, $2, $3)`,
		userID, w.ID, amount,
	)
	if err != nil {
		return nil, false, fmt.Errorf("failed to insert ledger entry: %w", err)
	}

	if err = tx.Commit(); err != nil {
		return nil, false, fmt.Errorf("failed to commit: %w", err)
	}

	return w, true, nil
}

func (r *Repo) ConfirmWithdrawal(ctx context.Context, id uuid.UUID) (*models.Withdrawal, error) {
	const q = `
		UPDATE withdrawals
		SET status = 'confirmed', updated_at = NOW()
		WHERE id = $1 AND status = 'pending'
		RETURNING id, user_id, amount, currency, destination,
		          idempotency_key, payload_hash, status, created_at, updated_at
	`

	row := r.db.QueryRowContext(ctx, q, id)
	w, err := scanWithdrawal(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, models.ErrNotFound
	}

	return w, err
}

func getByIdempotencyKeyTx(ctx context.Context, tx *sql.Tx, key string) (*models.Withdrawal, error) {
	const q = `
		SELECT id, user_id, amount, currency, destination,
		       idempotency_key, payload_hash, status, created_at, updated_at
		FROM withdrawals
		WHERE idempotency_key = $1
	`

	row := tx.QueryRowContext(ctx, q, key)
	w, err := scanWithdrawal(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	return w, err
}

func (r *Repo) getByIdempotencyKeyNoTx(ctx context.Context, key string) (*models.Withdrawal, error) {
	const q = `
		SELECT id, user_id, amount, currency, destination,
		       idempotency_key, payload_hash, status, created_at, updated_at
		FROM withdrawals WHERE idempotency_key = $1
	`

	row := r.db.QueryRowContext(ctx, q, key)
	w, err := scanWithdrawal(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	return w, err
}

func scanWithdrawal(row *sql.Row) (*models.Withdrawal, error) {
	var w models.Withdrawal
	err := row.Scan(
		&w.ID, &w.UserID, &w.Amount, &w.Currency, &w.Destination,
		&w.IdempotencyKey, &w.PayloadHash, &w.Status,
		&w.CreatedAt, &w.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	
	return &w, nil
}

func isPgError(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
