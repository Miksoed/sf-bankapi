package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"bankapi/internal/models"
)

// CardRepository encapsulates all SQL access to the "cards" table.
type CardRepository struct {
	db *sql.DB
}

func NewCardRepository(db *sql.DB) *CardRepository {
	return &CardRepository{db: db}
}

// Create inserts a new card record.
func (r *CardRepository) Create(ctx context.Context, c *models.Card) error {
	const query = `
		INSERT INTO cards (account_id, card_number_enc, card_number_hmac, expiry_enc, cvv_hash, cardholder_name)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at`

	err := r.db.QueryRowContext(ctx, query,
		c.AccountID, c.CardNumberEnc, c.CardNumberHMAC, c.ExpiryEnc, c.CVVHash, c.CardholderName,
	).Scan(&c.ID, &c.CreatedAt)

	if err != nil {
		return fmt.Errorf("creating card: %w", err)
	}
	return nil
}

// GetByID fetches a card by id. Returns ErrNotFound if it doesn't exist.
func (r *CardRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Card, error) {
	const query = `
		SELECT id, account_id, card_number_enc, card_number_hmac, expiry_enc, cvv_hash, cardholder_name, created_at
		FROM cards WHERE id = $1`

	var c models.Card
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&c.ID, &c.AccountID, &c.CardNumberEnc, &c.CardNumberHMAC, &c.ExpiryEnc, &c.CVVHash, &c.CardholderName, &c.CreatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("fetching card: %w", err)
	}
	return &c, nil
}

// ListByAccountID returns all cards for a given account.
func (r *CardRepository) ListByAccountID(ctx context.Context, accountID uuid.UUID) ([]models.Card, error) {
	const query = `
		SELECT id, account_id, card_number_enc, card_number_hmac, expiry_enc, cvv_hash, cardholder_name, created_at
		FROM cards WHERE account_id = $1 ORDER BY created_at`

	rows, err := r.db.QueryContext(ctx, query, accountID)
	if err != nil {
		return nil, fmt.Errorf("listing cards: %w", err)
	}
	defer rows.Close()

	var result []models.Card
	for rows.Next() {
		var c models.Card
		if err := rows.Scan(&c.ID, &c.AccountID, &c.CardNumberEnc, &c.CardNumberHMAC, &c.ExpiryEnc, &c.CVVHash, &c.CardholderName, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning card: %w", err)
		}
		result = append(result, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating cards: %w", err)
	}
	return result, nil
}
