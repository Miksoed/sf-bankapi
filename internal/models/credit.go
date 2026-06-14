package models

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Credit represents a row in the "credits" table.
type Credit struct {
	ID             uuid.UUID `json:"id"`
	AccountID      uuid.UUID `json:"account_id"`
	Principal      float64   `json:"principal"`
	InterestRate   float64   `json:"interest_rate"` // annual percentage rate
	TermMonths     int       `json:"term_months"`
	MonthlyPayment float64   `json:"monthly_payment"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
}

// PaymentSchedule represents a row in the "payment_schedules" table.
type PaymentSchedule struct {
	ID             uuid.UUID  `json:"id"`
	CreditID       uuid.UUID  `json:"credit_id"`
	PaymentNumber  int        `json:"payment_number"`
	DueDate        time.Time  `json:"due_date"`
	AmountDue      float64    `json:"amount_due"`
	PrincipalPart  float64    `json:"principal_part"`
	InterestPart   float64    `json:"interest_part"`
	Penalty        float64    `json:"penalty"`
	Status         string     `json:"status"`
	PaidAt         *time.Time `json:"paid_at,omitempty"`
}

// CreateCreditRequest is the payload for issuing a new credit (loan).
type CreateCreditRequest struct {
	AccountID    uuid.UUID `json:"account_id"`
	Principal    float64   `json:"principal"`
	TermMonths   int       `json:"term_months"`
	InterestRate float64   `json:"interest_rate,omitempty"` // optional override; if zero, derived from CBR key rate + margin
}

func (r *CreateCreditRequest) Validate() error {
	if r.AccountID == uuid.Nil {
		return errors.New("account_id is required")
	}
	if r.Principal <= 0 {
		return errors.New("principal must be greater than zero")
	}
	if r.TermMonths <= 0 || r.TermMonths > 600 {
		return errors.New("term_months must be between 1 and 600")
	}
	if r.InterestRate < 0 {
		return errors.New("interest_rate cannot be negative")
	}
	return nil
}

// BalancePredictionPoint represents the predicted balance on a given date.
type BalancePredictionPoint struct {
	Date    time.Time `json:"date"`
	Balance float64   `json:"balance"`
}

// AnalyticsResponse represents the aggregated analytics for a user.
type AnalyticsResponse struct {
	PeriodStart      time.Time `json:"period_start"`
	PeriodEnd        time.Time `json:"period_end"`
	TotalIncome      float64   `json:"total_income"`
	TotalExpense     float64   `json:"total_expense"`
	NetChange        float64   `json:"net_change"`
	CreditLoad       float64   `json:"credit_load"`       // total outstanding credit obligations
	CreditLoadRatio  float64   `json:"credit_load_ratio"` // credit load vs total balance, 0..1+
	ActiveCredits    int       `json:"active_credits"`
}
