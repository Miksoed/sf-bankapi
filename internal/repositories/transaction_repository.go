package repositories

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"bankapi/internal/models"
)

// TransactionRepository encapsulates all SQL access to the "transactions" table.
type TransactionRepository struct {
	db *sql.DB
}

func NewTransactionRepository(db *sql.DB) *TransactionRepository {
	return &TransactionRepository{db: db}
}

// Create inserts a new transaction record within a transaction (tx may be
// nil to run outside a transaction, e.g. for the scheduler).
func (r *TransactionRepository) Create(ctx context.Context, tx *sql.Tx, t *models.Transaction) error {
	const query = `
		INSERT INTO transactions (account_id, related_account_id, type, amount, description)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at`

	var execer interface {
		QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
	}
	if tx != nil {
		execer = tx
	} else {
		execer = r.db
	}

	var relatedAccountID interface{}
	if t.RelatedAccountID != nil {
		relatedAccountID = *t.RelatedAccountID
	}

	err := execer.QueryRowContext(ctx, query, t.AccountID, relatedAccountID, t.Type, t.Amount, t.Description).
		Scan(&t.ID, &t.CreatedAt)
	if err != nil {
		return fmt.Errorf("creating transaction: %w", err)
	}
	return nil
}

// ListByAccountID returns all transactions for an account ordered by date descending.
func (r *TransactionRepository) ListByAccountID(ctx context.Context, accountID uuid.UUID, limit int) ([]models.Transaction, error) {
	const query = `
		SELECT id, account_id, related_account_id, type, amount, description, created_at
		FROM transactions WHERE account_id = $1
		ORDER BY created_at DESC
		LIMIT $2`

	if limit <= 0 {
		limit = 100
	}

	rows, err := r.db.QueryContext(ctx, query, accountID, limit)
	if err != nil {
		return nil, fmt.Errorf("listing transactions: %w", err)
	}
	defer rows.Close()

	var result []models.Transaction
	for rows.Next() {
		var t models.Transaction
		var related uuid.NullUUID
		var desc sql.NullString
		if err := rows.Scan(&t.ID, &t.AccountID, &related, &t.Type, &t.Amount, &desc, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning transaction: %w", err)
		}
		if related.Valid {
			id := related.UUID
			t.RelatedAccountID = &id
		}
		t.Description = desc.String
		result = append(result, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating transactions: %w", err)
	}
	return result, nil
}

// SumByTypeInPeriod sums transaction amounts for a given account, filtered
// by a set of transaction types, within the given period [from, to).
func (r *TransactionRepository) SumByTypeInPeriod(ctx context.Context, accountID uuid.UUID, types []models.TransactionType, from, to time.Time) (float64, error) {
	const query = `
		SELECT COALESCE(SUM(amount), 0)
		FROM transactions
		WHERE account_id = $1
		  AND type = ANY($2)
		  AND created_at >= $3
		  AND created_at < $4`

	strTypes := make([]string, len(types))
	for i, t := range types {
		strTypes[i] = string(t)
	}

	var sum float64
	err := r.db.QueryRowContext(ctx, query, accountID, pq.Array(strTypes), from, to).Scan(&sum)
	if err != nil {
		return 0, fmt.Errorf("summing transactions: %w", err)
	}
	return sum, nil
}

// ScheduledOutflowsInPeriod sums payment_schedules.amount_due for pending
// payments belonging to credits on the given account, with due dates in
// [from, to). Used for balance prediction.
func (r *TransactionRepository) ScheduledOutflowsInPeriod(ctx context.Context, accountID uuid.UUID, from, to time.Time) (float64, error) {
	const query = `
		SELECT COALESCE(SUM(ps.amount_due + ps.penalty), 0)
		FROM payment_schedules ps
		JOIN credits c ON c.id = ps.credit_id
		WHERE c.account_id = $1
		  AND ps.status = 'pending'
		  AND ps.due_date >= $2
		  AND ps.due_date < $3`

	var sum float64
	err := r.db.QueryRowContext(ctx, query, accountID, from, to).Scan(&sum)
	if err != nil {
		return 0, fmt.Errorf("summing scheduled outflows: %w", err)
	}
	return sum, nil
}
