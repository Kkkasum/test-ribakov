package tests

import (
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"ribakov/internal/models"
	"ribakov/internal/repo"
	"ribakov/internal/service"
)

func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:5432/withdrawals?sslmode=disable"
	}
	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	require.NoError(t, db.PingContext(t.Context()))
	t.Cleanup(func() { db.Close() })
	return db
}

func newTestService(t *testing.T, db *sql.DB) *service.Service {
	t.Helper()
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return service.New(repo.New(db), log)
}

func createTestUser(t *testing.T, db *sql.DB, balance int64) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := db.QueryRowContext(t.Context(),
		`INSERT INTO users (balance, currency) VALUES ($1, 'USDT') RETURNING id`,
		balance,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

func TestCreateWithdrawal_Success(t *testing.T) {
	db := newTestDB(t)
	svc := newTestService(t, db)

	userID := createTestUser(t, db, 500)
	ikey := fmt.Sprintf("test-success-%s", uuid.New())

	req := &models.CreateWithdrawalRequest{
		UserID:         userID.String(),
		Amount:         100,
		Currency:       "USDT",
		Destination:    "TRXdestination1",
		IdempotencyKey: ikey,
	}

	w, isNew, err := svc.CreateWithdrawal(t.Context(), req)

	require.NoError(t, err)
	assert.True(t, isNew, "should be a new withdrawal")
	assert.Equal(t, models.StatusPending, w.Status)
	assert.Equal(t, int64(100), w.Amount)
	assert.Equal(t, "USDT", w.Currency)
	assert.Equal(t, "TRXdestination1", w.Destination)

	// Verify balance was actually deducted.
	var balance int64
	require.NoError(t, db.QueryRowContext(t.Context(),
		`SELECT balance FROM users WHERE id = $1`, userID,
	).Scan(&balance))
	assert.Equal(t, int64(400), balance, "expected balance 400, got %d", balance)
}

func TestCreateWithdrawal_InsufficientBalance(t *testing.T) {
	db := newTestDB(t)
	svc := newTestService(t, db)

	userID := createTestUser(t, db, 50)

	req := &models.CreateWithdrawalRequest{
		UserID:         userID.String(),
		Amount:         100,
		Currency:       "USDT",
		Destination:    "TRXdestination2",
		IdempotencyKey: fmt.Sprintf("test-nsf-%s", uuid.New()),
	}

	w, _, err := svc.CreateWithdrawal(t.Context(), req)

	assert.Nil(t, w)
	assert.ErrorIs(t, err, models.ErrInsufficientBalance)

	// Balance must remain unchanged.
	var balance int64
	require.NoError(t, db.QueryRowContext(t.Context(),
		`SELECT balance FROM users WHERE id = $1`, userID,
	).Scan(&balance))
	assert.Equal(t, int64(50), balance, "balance should be unchanged")
}

func TestCreateWithdrawal_InvalidAmount(t *testing.T) {
	db := newTestDB(t)
	svc := newTestService(t, db)
	userID := createTestUser(t, db, 500)

	for _, amount := range []int64{0, -1, -100} {
		t.Run(fmt.Sprintf("amount=%d", amount), func(t *testing.T) {
			_, _, err := svc.CreateWithdrawal(t.Context(), &models.CreateWithdrawalRequest{
				UserID:         userID.String(),
				Amount:         amount,
				Currency:       "USDT",
				Destination:    "dest",
				IdempotencyKey: fmt.Sprintf("test-invalid-%d-%s", amount, uuid.New()),
			})
			assert.ErrorIs(t, err, models.ErrInvalidAmount)
		})
	}
}

func TestCreateWithdrawal_Idempotency(t *testing.T) {
	db := newTestDB(t)
	svc := newTestService(t, db)

	userID := createTestUser(t, db, 500)
	ikey := fmt.Sprintf("test-idempotency-%s", uuid.New())

	req := &models.CreateWithdrawalRequest{
		UserID:         userID.String(),
		Amount:         100,
		Currency:       "USDT",
		Destination:    "TRXidem1",
		IdempotencyKey: ikey,
	}

	w1, isNew1, err := svc.CreateWithdrawal(t.Context(), req)
	require.NoError(t, err)
	assert.True(t, isNew1)

	w2, isNew2, err := svc.CreateWithdrawal(t.Context(), req)
	require.NoError(t, err)
	assert.False(t, isNew2, "second call should not create a new withdrawal")
	assert.Equal(t, w1.ID, w2.ID, "both calls must return the same withdrawal ID")

	reqDiff := &models.CreateWithdrawalRequest{
		UserID:         userID.String(),
		Amount:         200,
		Currency:       "USDT",
		Destination:    "TRXidem1",
		IdempotencyKey: ikey,
	}
	_, _, err = svc.CreateWithdrawal(t.Context(), reqDiff)
	assert.ErrorIs(t, err, models.ErrIdempotencyConflict)

	var balance int64
	require.NoError(t, db.QueryRowContext(t.Context(),
		`SELECT balance FROM users WHERE id = $1`, userID,
	).Scan(&balance))
	assert.Equal(t, int64(400), balance, "balance should be 400 (deducted once)")
}

func TestCreateWithdrawal_Concurrent(t *testing.T) {
	const (
		goroutines  = 10
		withdrawAmt = int64(100)
		initialBal  = int64(goroutines/2) * withdrawAmt // 500
	)

	db := newTestDB(t)
	svc := newTestService(t, db)
	userID := createTestUser(t, db, initialBal)

	var (
		wg        sync.WaitGroup
		successes atomic.Int32
		failures  atomic.Int32
	)

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			_, _, err := svc.CreateWithdrawal(t.Context(), &models.CreateWithdrawalRequest{
				UserID:         userID.String(),
				Amount:         withdrawAmt,
				Currency:       "USDT",
				Destination:    fmt.Sprintf("TRXconcurrent%d", n),
				IdempotencyKey: fmt.Sprintf("test-concurrent-%s-%d", uuid.New(), n),
			})
			if err == nil {
				successes.Add(1)
			} else {
				assert.ErrorIs(t, err, models.ErrInsufficientBalance,
					"concurrent failure should be ErrInsufficientBalance, got: %v", err)
				failures.Add(1)
			}
		}(i)
	}

	wg.Wait()

	assert.Equal(t, int32(goroutines/2), successes.Load(),
		"expected exactly %d successes", goroutines/2)
	assert.Equal(t, int32(goroutines/2), failures.Load(),
		"expected exactly %d failures", goroutines/2)

	var balance int64
	require.NoError(t, db.QueryRowContext(t.Context(),
		`SELECT balance FROM users WHERE id = $1`, userID,
	).Scan(&balance))
	assert.Equal(t, int64(0), balance, "final balance should be 0, got %d", balance)
}

func TestGetWithdrawal(t *testing.T) {
	db := newTestDB(t)
	svc := newTestService(t, db)
	userID := createTestUser(t, db, 500)

	req := &models.CreateWithdrawalRequest{
		UserID:         userID.String(),
		Amount:         50,
		Currency:       "USDT",
		Destination:    "TRXget1",
		IdempotencyKey: fmt.Sprintf("test-get-%s", uuid.New()),
	}

	created, _, err := svc.CreateWithdrawal(t.Context(), req)
	require.NoError(t, err)

	fetched, err := svc.GetWithdrawal(t.Context(), created.ID.String())
	require.NoError(t, err)
	assert.Equal(t, created.ID, fetched.ID)
	assert.Equal(t, models.StatusPending, fetched.Status)
}

func TestConfirmWithdrawal(t *testing.T) {
	db := newTestDB(t)
	svc := newTestService(t, db)
	userID := createTestUser(t, db, 500)

	req := &models.CreateWithdrawalRequest{
		UserID:         userID.String(),
		Amount:         50,
		Currency:       "USDT",
		Destination:    "TRXconfirm1",
		IdempotencyKey: fmt.Sprintf("test-confirm-%s", uuid.New()),
	}

	created, _, err := svc.CreateWithdrawal(t.Context(), req)
	require.NoError(t, err)

	confirmed, err := svc.ConfirmWithdrawal(t.Context(), created.ID.String())
	require.NoError(t, err)
	assert.Equal(t, models.StatusConfirmed, confirmed.Status)

	_, err = svc.ConfirmWithdrawal(t.Context(), created.ID.String())
	assert.ErrorIs(t, err, models.ErrNotFound)
}
