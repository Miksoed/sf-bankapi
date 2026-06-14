package models

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Card represents a row in the "cards" table.
// CardNumberEnc and ExpiryEnc hold PGP-encrypted ciphertext.
// CardNumberHMAC is an HMAC-SHA256 hex digest of the plaintext card number,
// used to verify integrity and to allow lookups without decryption.
// CVVHash is a bcrypt hash of the CVV (cannot be reversed).
type Card struct {
	ID              uuid.UUID `json:"id"`
	AccountID       uuid.UUID `json:"account_id"`
	CardNumberEnc   []byte    `json:"-"`
	CardNumberHMAC  string    `json:"-"`
	ExpiryEnc       []byte    `json:"-"`
	CVVHash         string    `json:"-"`
	CardholderName  string    `json:"cardholder_name"`
	CreatedAt       time.Time `json:"created_at"`
}

// CardResponse is the representation of a card returned to its owner,
// with the card number decrypted and the expiry decrypted, but CVV never
// returned (it is one-way hashed and cannot be recovered).
type CardResponse struct {
	ID             uuid.UUID `json:"id"`
	AccountID      uuid.UUID `json:"account_id"`
	CardNumber     string    `json:"card_number"`
	ExpiryDate     string    `json:"expiry_date"`
	CVV            string    `json:"cvv,omitempty"`
	CardholderName string    `json:"cardholder_name"`
	CreatedAt      time.Time `json:"created_at"`
}

// CardListItem is a masked representation suitable for listing many cards.
type CardListItem struct {
	ID             uuid.UUID `json:"id"`
	AccountID      uuid.UUID `json:"account_id"`
	MaskedNumber   string    `json:"masked_number"`
	ExpiryDate     string    `json:"expiry_date"`
	CardholderName string    `json:"cardholder_name"`
	CreatedAt      time.Time `json:"created_at"`
}

// IssueCardRequest is the payload for POST /cards.
type IssueCardRequest struct {
	AccountID      uuid.UUID `json:"account_id"`
	CardholderName string    `json:"cardholder_name"`
}

func (r *IssueCardRequest) Validate() error {
	if r.AccountID == uuid.Nil {
		return errors.New("account_id is required")
	}
	if len(r.CardholderName) < 2 || len(r.CardholderName) > 100 {
		return errors.New("cardholder_name must be between 2 and 100 characters")
	}
	return nil
}
