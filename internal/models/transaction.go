package models

import (
	"time"

	"github.com/google/uuid"
)

// TransactionType enumerates the supported transaction kinds.
type TransactionType string

const (
	TxDeposit      TransactionType = "deposit"
	TxWithdrawal   TransactionType = "withdrawal"
	TxTransferIn   TransactionType = "transfer_in"
	TxTransferOut  TransactionType = "transfer_out"
	TxCreditPayment TransactionType = "credit_payment"
	TxPenalty      TransactionType = "penalty"
)

// Transaction represents a row in the "transactions" table.
type Transaction struct {
	ID                uuid.UUID        `json:"id"`
	AccountID         uuid.UUID        `json:"account_id"`
	RelatedAccountID  *uuid.UUID       `json:"related_account_id,omitempty"`
	Type              TransactionType  `json:"type"`
	Amount            float64          `json:"amount"`
	Description       string           `json:"description,omitempty"`
	CreatedAt         time.Time        `json:"created_at"`
}
