package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"bankapi/internal/models"
)

// CreditRepository encapsulates SQL access to "credits" and "payment_schedules" tables.
type CreditRepository struct {
	db *sql.DB
}

func NewCreditRepository(db *sql.DB) *CreditRepository {
	return &CreditRepository{db: db}
}

// Create inserts a new credit record.
func (r *CreditRepository) Create(ctx context.Context, c *models.Credit) error {
	const query = `
		INSERT INTO credits (account_id, principal, interest_rate, term_months, monthly_payment, status)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at`

	if c.Status == "" {
		c.Status = "active"
	}

	err := r.db.QueryRowContext(ctx, query, c.AccountID, c.Principal, c.InterestRate, c.TermMonths, c.MonthlyPayment, c.Status).
		Scan(&c.ID, &c.CreatedAt)
	if err != nil {
		return fmt.Errorf("creating credit: %w", err)
	}
	return nil
}

// GetByID fetches a credit by id.
func (r *CreditRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Credit, error) {
	const query = `
		SELECT id, account_id, principal, interest_rate, term_months, monthly_payment, status, created_at
		FROM credits WHERE id = $1`

	var c models.Credit
	err := r.db.QueryRowContext(ctx, query, id).
		Scan(&c.ID, &c.AccountID, &c.Principal, &c.InterestRate, &c.TermMonths, &c.MonthlyPayment, &c.Status, &c.CreatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("fetching credit: %w", err)
	}
	return &c, nil
}

// ListByAccountID returns all credits for a given account.
func (r *CreditRepository) ListByAccountID(ctx context.Context, accountID uuid.UUID) ([]models.Credit, error) {
	const query = `
		SELECT id, account_id, principal, interest_rate, term_months, monthly_payment, status, created_at
		FROM credits WHERE account_id = $1 ORDER BY created_at DESC`

	rows, err := r.db.QueryContext(ctx, query, accountID)
	if err != nil {
		return nil, fmt.Errorf("listing credits: %w", err)
	}
	defer rows.Close()

	var result []models.Credit
	for rows.Next() {
		var c models.Credit
		if err := rows.Scan(&c.ID, &c.AccountID, &c.Principal, &c.InterestRate, &c.TermMonths, &c.MonthlyPayment, &c.Status, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning credit: %w", err)
		}
		result = append(result, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating credits: %w", err)
	}
	return result, nil
}

// ListActiveByAccountID returns all credits with status 'active' for a given account.
func (r *CreditRepository) ListActiveByAccountID(ctx context.Context, accountID uuid.UUID) ([]models.Credit, error) {
	const query = `
		SELECT id, account_id, principal, interest_rate, term_months, monthly_payment, status, created_at
		FROM credits WHERE account_id = $1 AND status = 'active' ORDER BY created_at`

	rows, err := r.db.QueryContext(ctx, query, accountID)
	if err != nil {
		return nil, fmt.Errorf("listing active credits: %w", err)
	}
	defer rows.Close()

	var result []models.Credit
	for rows.Next() {
		var c models.Credit
		if err := rows.Scan(&c.ID, &c.AccountID, &c.Principal, &c.InterestRate, &c.TermMonths, &c.MonthlyPayment, &c.Status, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning credit: %w", err)
		}
		result = append(result, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating credits: %w", err)
	}
	return result, nil
}

// UpdateStatus updates the status of a credit (e.g. to 'closed').
func (r *CreditRepository) UpdateStatus(ctx context.Context, tx *sql.Tx, id uuid.UUID, status string) error {
	const query = `UPDATE credits SET status = $1 WHERE id = $2`
	var err error
	if tx != nil {
		_, err = tx.ExecContext(ctx, query, status, id)
	} else {
		_, err = r.db.ExecContext(ctx, query, status, id)
	}
	if err != nil {
		return fmt.Errorf("updating credit status: %w", err)
	}
	return nil
}

// CreateScheduleEntries inserts multiple payment schedule rows in bulk.
func (r *CreditRepository) CreateScheduleEntries(ctx context.Context, entries []models.PaymentSchedule) error {
	if len(entries) == 0 {
		return nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	const query = `
		INSERT INTO payment_schedules
			(credit_id, payment_number, due_date, amount_due, principal_part, interest_part, penalty, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return fmt.Errorf("preparing statement: %w", err)
	}
	defer stmt.Close()

	for _, e := range entries {
		status := e.Status
		if status == "" {
			status = "pending"
		}
		if _, err := stmt.ExecContext(ctx, e.CreditID, e.PaymentNumber, e.DueDate, e.AmountDue, e.PrincipalPart, e.InterestPart, e.Penalty, status); err != nil {
			return fmt.Errorf("inserting schedule entry: %w", err)
		}
	}

	return tx.Commit()
}

// ListScheduleByCreditID returns the full payment schedule for a credit, ordered by payment number.
func (r *CreditRepository) ListScheduleByCreditID(ctx context.Context, creditID uuid.UUID) ([]models.PaymentSchedule, error) {
	const query = `
		SELECT id, credit_id, payment_number, due_date, amount_due, principal_part, interest_part, penalty, status, paid_at
		FROM payment_schedules WHERE credit_id = $1 ORDER BY payment_number`

	rows, err := r.db.QueryContext(ctx, query, creditID)
	if err != nil {
		return nil, fmt.Errorf("listing payment schedule: %w", err)
	}
	defer rows.Close()

	var result []models.PaymentSchedule
	for rows.Next() {
		var p models.PaymentSchedule
		var paidAt sql.NullTime
		if err := rows.Scan(&p.ID, &p.CreditID, &p.PaymentNumber, &p.DueDate, &p.AmountDue, &p.PrincipalPart, &p.InterestPart, &p.Penalty, &p.Status, &paidAt); err != nil {
			return nil, fmt.Errorf("scanning payment schedule: %w", err)
		}
		if paidAt.Valid {
			t := paidAt.Time
			p.PaidAt = &t
		}
		result = append(result, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating payment schedule: %w", err)
	}
	return result, nil
}

// ListDuePending returns all pending payment schedule entries whose due
// date is on or before the given reference time. Used by the scheduler.
func (r *CreditRepository) ListDuePending(ctx context.Context, asOf time.Time) ([]models.PaymentSchedule, error) {
	const query = `
		SELECT id, credit_id, payment_number, due_date, amount_due, principal_part, interest_part, penalty, status, paid_at
		FROM payment_schedules
		WHERE status = 'pending' AND due_date <= $1
		ORDER BY due_date`

	rows, err := r.db.QueryContext(ctx, query, asOf)
	if err != nil {
		return nil, fmt.Errorf("listing due payment schedules: %w", err)
	}
	defer rows.Close()

	var result []models.PaymentSchedule
	for rows.Next() {
		var p models.PaymentSchedule
		var paidAt sql.NullTime
		if err := rows.Scan(&p.ID, &p.CreditID, &p.PaymentNumber, &p.DueDate, &p.AmountDue, &p.PrincipalPart, &p.InterestPart, &p.Penalty, &p.Status, &paidAt); err != nil {
			return nil, fmt.Errorf("scanning payment schedule: %w", err)
		}
		if paidAt.Valid {
			t := paidAt.Time
			p.PaidAt = &t
		}
		result = append(result, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating payment schedules: %w", err)
	}
	return result, nil
}

// MarkPaid marks a payment schedule entry as paid within a transaction.
func (r *CreditRepository) MarkPaid(ctx context.Context, tx *sql.Tx, id uuid.UUID, paidAt time.Time) error {
	const query = `UPDATE payment_schedules SET status = 'paid', paid_at = $1 WHERE id = $2`
	_, err := tx.ExecContext(ctx, query, paidAt, id)
	if err != nil {
		return fmt.Errorf("marking payment as paid: %w", err)
	}
	return nil
}

// MarkOverdueWithPenalty marks a payment schedule entry as overdue and adds
// a penalty amount, within a transaction.
func (r *CreditRepository) MarkOverdueWithPenalty(ctx context.Context, tx *sql.Tx, id uuid.UUID, penalty float64) error {
	const query = `UPDATE payment_schedules SET status = 'overdue', penalty = penalty + $1 WHERE id = $2`
	_, err := tx.ExecContext(ctx, query, penalty, id)
	if err != nil {
		return fmt.Errorf("marking payment overdue: %w", err)
	}
	return nil
}

// BeginTx starts a new database transaction.
func (r *CreditRepository) BeginTx(ctx context.Context) (*sql.Tx, error) {
	return r.db.BeginTx(ctx, nil)
}
