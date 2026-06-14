package models

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Account represents a row in the "accounts" table. Only RUB is supported.
type Account struct {
	ID            uuid.UUID `json:"id"`
	UserID        uuid.UUID `json:"user_id"`
	Currency      string    `json:"currency"`
	Balance       float64   `json:"balance"`
	AccountNumber string    `json:"account_number"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// CreateAccountRequest is the payload for POST /accounts.
// Currency is optional; if omitted it defaults to RUB. Any value other
// than RUB is rejected, as the service only supports RUB accounts.
type CreateAccountRequest struct {
	Currency string `json:"currency"`
}

func (r *CreateAccountRequest) Validate() error {
	if r.Currency == "" {
		r.Currency = "RUB"
	}
	if r.Currency != "RUB" {
		return errors.New("only RUB currency is supported")
	}
	return nil
}

// DepositRequest is the payload for depositing funds into an account.
type DepositRequest struct {
	Amount float64 `json:"amount"`
}

func (r *DepositRequest) Validate() error {
	if r.Amount <= 0 {
		return errors.New("amount must be greater than zero")
	}
	return nil
}

// WithdrawRequest is the payload for withdrawing funds from an account.
type WithdrawRequest struct {
	Amount float64 `json:"amount"`
}

func (r *WithdrawRequest) Validate() error {
	if r.Amount <= 0 {
		return errors.New("amount must be greater than zero")
	}
	return nil
}

// TransferRequest is the payload for POST /transfer.
type TransferRequest struct {
	FromAccountID uuid.UUID `json:"from_account_id"`
	ToAccountID   uuid.UUID `json:"to_account_id"`
	Amount        float64   `json:"amount"`
}

func (r *TransferRequest) Validate() error {
	if r.FromAccountID == uuid.Nil || r.ToAccountID == uuid.Nil {
		return errors.New("from_account_id and to_account_id are required")
	}
	if r.FromAccountID == r.ToAccountID {
		return errors.New("cannot transfer to the same account")
	}
	if r.Amount <= 0 {
		return errors.New("amount must be greater than zero")
	}
	return nil
}
