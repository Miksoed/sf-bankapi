package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"bankapi/internal/models"
)

// AccountRepository encapsulates all SQL access to the "accounts" table.
type AccountRepository struct {
	db *sql.DB
}

func NewAccountRepository(db *sql.DB) *AccountRepository {
	return &AccountRepository{db: db}
}

// Create inserts a new account and returns the created record with
// generated fields populated.
func (r *AccountRepository) Create(ctx context.Context, a *models.Account) error {
	const query = `
		INSERT INTO accounts (user_id, currency, balance, account_number)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at`

	err := r.db.QueryRowContext(ctx, query, a.UserID, a.Currency, a.Balance, a.AccountNumber).
		Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt)

	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return ErrAlreadyExists
		}
		return fmt.Errorf("creating account: %w", err)
	}
	return nil
}

// GetByID fetches an account by id. Returns ErrNotFound if it doesn't exist.
func (r *AccountRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Account, error) {
	const query = `
		SELECT id, user_id, currency, balance, account_number, created_at, updated_at
		FROM accounts WHERE id = $1`

	var a models.Account
	err := r.db.QueryRowContext(ctx, query, id).
		Scan(&a.ID, &a.UserID, &a.Currency, &a.Balance, &a.AccountNumber, &a.CreatedAt, &a.UpdatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("fetching account: %w", err)
	}
	return &a, nil
}

// GetByIDForUpdate fetches an account by id within a transaction, locking
// the row with FOR UPDATE to prevent concurrent modification (used for
// transfers, deposits, withdrawals, and credit payment processing).
func (r *AccountRepository) GetByIDForUpdate(ctx context.Context, tx *sql.Tx, id uuid.UUID) (*models.Account, error) {
	const query = `
		SELECT id, user_id, currency, balance, account_number, created_at, updated_at
		FROM accounts WHERE id = $1 FOR UPDATE`

	var a models.Account
	err := tx.QueryRowContext(ctx, query, id).
		Scan(&a.ID, &a.UserID, &a.Currency, &a.Balance, &a.AccountNumber, &a.CreatedAt, &a.UpdatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("fetching account for update: %w", err)
	}
	return &a, nil
}

// ListByUserID returns all accounts belonging to a given user.
func (r *AccountRepository) ListByUserID(ctx context.Context, userID uuid.UUID) ([]models.Account, error) {
	const query = `
		SELECT id, user_id, currency, balance, account_number, created_at, updated_at
		FROM accounts WHERE user_id = $1 ORDER BY created_at`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("listing accounts: %w", err)
	}
	defer rows.Close()

	var result []models.Account
	for rows.Next() {
		var a models.Account
		if err := rows.Scan(&a.ID, &a.UserID, &a.Currency, &a.Balance, &a.AccountNumber, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning account: %w", err)
		}
		result = append(result, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating accounts: %w", err)
	}
	return result, nil
}

// UpdateBalance sets a new balance for the account with the given id,
// within a transaction. Returns ErrConflict if the resulting balance would
// be negative (defense in depth; callers should also check before calling).
func (r *AccountRepository) UpdateBalance(ctx context.Context, tx *sql.Tx, id uuid.UUID, newBalance float64) error {
	const query = `UPDATE accounts SET balance = $1, updated_at = now() WHERE id = $2`

	if newBalance < 0 {
		return ErrConflict
	}

	res, err := tx.ExecContext(ctx, query, newBalance, id)
	if err != nil {
		return fmt.Errorf("updating account balance: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// BeginTx starts a new database transaction.
func (r *AccountRepository) BeginTx(ctx context.Context) (*sql.Tx, error) {
	return r.db.BeginTx(ctx, nil)
}
