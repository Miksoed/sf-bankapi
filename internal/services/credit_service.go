package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"

	"bankapi/internal/models"
	"bankapi/internal/repositories"
)

// CreditService implements loan issuance with annuity payment calculation,
// payment schedule generation, and automated payment processing including
// overdue penalties.
type CreditService struct {
	credits      *repositories.CreditRepository
	accounts     *repositories.AccountRepository
	transactions *repositories.TransactionRepository
	users        *repositories.UserRepository
	cbr          *CBRClient
	mail         *MailService
	penaltyPct   float64
	logger       *logrus.Logger
}

func NewCreditService(
	credits *repositories.CreditRepository,
	accounts *repositories.AccountRepository,
	transactions *repositories.TransactionRepository,
	users *repositories.UserRepository,
	cbr *CBRClient,
	mail *MailService,
	penaltyPct float64,
	logger *logrus.Logger,
) *CreditService {
	return &CreditService{
		credits:      credits,
		accounts:     accounts,
		transactions: transactions,
		users:        users,
		cbr:          cbr,
		mail:         mail,
		penaltyPct:   penaltyPct,
		logger:       logger,
	}
}

// CreateCredit issues a new loan on the given account. If the request does
// not specify an interest rate, the rate is derived from the CBR key rate
// plus the bank's margin (handled by CBRClient). The annuity monthly
// payment is calculated and a full payment schedule is generated and stored.
func (s *CreditService) CreateCredit(ctx context.Context, userID uuid.UUID, req models.CreateCreditRequest) (*models.Credit, []models.PaymentSchedule, error) {
	if err := req.Validate(); err != nil {
		return nil, nil, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}

	account, err := s.accounts.GetByID(ctx, req.AccountID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, nil, ErrNotFound
		}
		return nil, nil, err
	}
	if account.UserID != userID {
		return nil, nil, ErrForbidden
	}

	rate := req.InterestRate
	if rate <= 0 {
		// Default fallback annual rate of 16% (typical CBR key rate) plus margin,
		// used only if the CBR service is unreachable.
		rate = s.cbr.GetRateOrFallback(16.0)
	}

	monthlyPayment := calculateAnnuityPayment(req.Principal, rate, req.TermMonths)

	credit := &models.Credit{
		AccountID:      req.AccountID,
		Principal:      req.Principal,
		InterestRate:   rate,
		TermMonths:     req.TermMonths,
		MonthlyPayment: monthlyPayment,
		Status:         "active",
	}

	if err := s.credits.Create(ctx, credit); err != nil {
		s.logger.WithError(err).Error("creating credit failed")
		return nil, nil, err
	}

	schedule := generatePaymentSchedule(credit)

	if err := s.credits.CreateScheduleEntries(ctx, schedule); err != nil {
		s.logger.WithError(err).Error("creating payment schedule failed")
		return nil, nil, err
	}

	s.logger.WithFields(logrus.Fields{
		"credit_id":       credit.ID,
		"account_id":      req.AccountID,
		"principal":       req.Principal,
		"rate":            rate,
		"monthly_payment": monthlyPayment,
	}).Info("credit issued")

	return credit, schedule, nil
}

// GetSchedule returns the payment schedule for a credit, verifying ownership.
func (s *CreditService) GetSchedule(ctx context.Context, userID, creditID uuid.UUID) ([]models.PaymentSchedule, error) {
	credit, err := s.credits.GetByID(ctx, creditID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	account, err := s.accounts.GetByID(ctx, credit.AccountID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if account.UserID != userID {
		return nil, ErrForbidden
	}

	return s.credits.ListScheduleByCreditID(ctx, creditID)
}

// ListCredits returns all credits for an account owned by the requesting user.
func (s *CreditService) ListCredits(ctx context.Context, userID, accountID uuid.UUID) ([]models.Credit, error) {
	account, err := s.accounts.GetByID(ctx, accountID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if account.UserID != userID {
		return nil, ErrForbidden
	}
	return s.credits.ListByAccountID(ctx, accountID)
}

// ProcessDuePayments is invoked by the scheduler. For every pending payment
// schedule entry that is due, it attempts to debit the corresponding
// account. If funds are sufficient, the payment is marked as paid, a
// transaction record is created, and an email notification is sent. If
// funds are insufficient, the entry is marked overdue and a 10% penalty is
// added to the amount due, with a notification email sent to the user.
func (s *CreditService) ProcessDuePayments(ctx context.Context) error {
	now := time.Now()

	due, err := s.credits.ListDuePending(ctx, now)
	if err != nil {
		return fmt.Errorf("listing due payments: %w", err)
	}

	for _, payment := range due {
		if err := s.processSinglePayment(ctx, payment, now); err != nil {
			s.logger.WithError(err).WithField("payment_id", payment.ID).Error("processing payment failed")
			// Continue processing other payments even if one fails.
			continue
		}
	}

	return nil
}

func (s *CreditService) processSinglePayment(ctx context.Context, payment models.PaymentSchedule, now time.Time) error {
	credit, err := s.credits.GetByID(ctx, payment.CreditID)
	if err != nil {
		return fmt.Errorf("fetching credit: %w", err)
	}

	totalDue := payment.AmountDue + payment.Penalty

	tx, err := s.accounts.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	account, err := s.accounts.GetByIDForUpdate(ctx, tx, credit.AccountID)
	if err != nil {
		return fmt.Errorf("fetching account: %w", err)
	}

	if account.Balance >= totalDue {
		newBalance := account.Balance - totalDue
		if err := s.accounts.UpdateBalance(ctx, tx, account.ID, newBalance); err != nil {
			return fmt.Errorf("updating account balance: %w", err)
		}

		if err := s.transactions.Create(ctx, tx, &models.Transaction{
			AccountID:   account.ID,
			Type:        models.TxCreditPayment,
			Amount:      totalDue,
			Description: fmt.Sprintf("Платеж по кредиту #%d", payment.PaymentNumber),
		}); err != nil {
			return err
		}

		if err := s.credits.MarkPaid(ctx, tx, payment.ID, now); err != nil {
			return err
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("committing transaction: %w", err)
		}

		s.logger.WithFields(logrus.Fields{
			"credit_id":  credit.ID,
			"payment_id": payment.ID,
			"amount":     totalDue,
		}).Info("credit payment processed")

		// Check if this was the last payment; if so, close the credit.
		if err := s.maybeCloseCredit(ctx, credit); err != nil {
			s.logger.WithError(err).Warn("failed to check/close credit")
		}

		// Send notification (non-blocking failure: log and continue).
		s.notifyPayment(account.ID, totalDue)

		return nil
	}

	// Insufficient funds: mark overdue and apply penalty.
	penalty := payment.AmountDue * (s.penaltyPct / 100.0)

	if err := s.credits.MarkOverdueWithPenalty(ctx, tx, payment.ID, penalty); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	s.logger.WithFields(logrus.Fields{
		"credit_id":  credit.ID,
		"payment_id": payment.ID,
		"penalty":    penalty,
	}).Warn("credit payment overdue, penalty applied")

	s.notifyPenalty(account.ID, penalty, totalDue+penalty)

	return nil
}

// maybeCloseCredit checks if all payment schedule entries for a credit are
// paid, and if so, marks the credit as closed.
func (s *CreditService) maybeCloseCredit(ctx context.Context, credit *models.Credit) error {
	schedule, err := s.credits.ListScheduleByCreditID(ctx, credit.ID)
	if err != nil {
		return err
	}

	for _, p := range schedule {
		if p.Status != "paid" {
			return nil
		}
	}

	return s.credits.UpdateStatus(ctx, nil, credit.ID, "closed")
}

// notifyPayment looks up the account owner's email and sends a payment notification.
func (s *CreditService) notifyPayment(accountID uuid.UUID, amount float64) {
	ctx := context.Background()
	account, err := s.accounts.GetByID(ctx, accountID)
	if err != nil {
		s.logger.WithError(err).Warn("failed to fetch account for notification")
		return
	}
	user, err := s.users.GetByID(ctx, account.UserID)
	if err != nil {
		s.logger.WithError(err).Warn("failed to fetch user for notification")
		return
	}
	if err := s.mail.SendPaymentNotification(user.Email, amount); err != nil {
		s.logger.WithError(err).Warn("failed to send payment notification email")
	}
}

// notifyPenalty looks up the account owner's email and sends a penalty notification.
func (s *CreditService) notifyPenalty(accountID uuid.UUID, penalty, totalDue float64) {
	ctx := context.Background()
	account, err := s.accounts.GetByID(ctx, accountID)
	if err != nil {
		s.logger.WithError(err).Warn("failed to fetch account for notification")
		return
	}
	user, err := s.users.GetByID(ctx, account.UserID)
	if err != nil {
		s.logger.WithError(err).Warn("failed to fetch user for notification")
		return
	}
	if err := s.mail.SendPenaltyNotification(user.Email, penalty, totalDue); err != nil {
		s.logger.WithError(err).Warn("failed to send penalty notification email")
	}
}

// calculateAnnuityPayment computes the fixed monthly annuity payment for a
// loan with the given principal, annual interest rate (in percent) and term
// in months, using the standard annuity formula:
//
//	A = P * (r * (1+r)^n) / ((1+r)^n - 1)
//
// where r is the monthly interest rate (annualRate/100/12) and n is the
// number of months. If the rate is zero, the payment is simply principal/term.
func calculateAnnuityPayment(principal float64, annualRatePercent float64, termMonths int) float64 {
	if termMonths <= 0 {
		return 0
	}
	monthlyRate := annualRatePercent / 100.0 / 12.0
	if monthlyRate == 0 {
		return roundMoney(principal / float64(termMonths))
	}

	factor := math.Pow(1+monthlyRate, float64(termMonths))
	payment := principal * (monthlyRate * factor) / (factor - 1)
	return roundMoney(payment)
}

// generatePaymentSchedule builds the full amortization schedule for a
// credit using the annuity method: each payment is the same total amount,
// with the interest portion decreasing and the principal portion increasing
// over time. The first payment is due one month after issuance.
func generatePaymentSchedule(credit *models.Credit) []models.PaymentSchedule {
	monthlyRate := credit.InterestRate / 100.0 / 12.0
	remainingPrincipal := credit.Principal
	schedule := make([]models.PaymentSchedule, 0, credit.TermMonths)

	issueDate := time.Now()

	for i := 1; i <= credit.TermMonths; i++ {
		interestPart := roundMoney(remainingPrincipal * monthlyRate)
		principalPart := roundMoney(credit.MonthlyPayment - interestPart)

		// On the last payment, adjust the principal part to account for
		// rounding drift so the loan is fully repaid.
		if i == credit.TermMonths {
			principalPart = roundMoney(remainingPrincipal)
		}

		amountDue := roundMoney(principalPart + interestPart)
		remainingPrincipal = roundMoney(remainingPrincipal - principalPart)
		if remainingPrincipal < 0 {
			remainingPrincipal = 0
		}

		dueDate := issueDate.AddDate(0, i, 0)

		schedule = append(schedule, models.PaymentSchedule{
			CreditID:      credit.ID,
			PaymentNumber: i,
			DueDate:       dueDate,
			AmountDue:     amountDue,
			PrincipalPart: principalPart,
			InterestPart:  interestPart,
			Penalty:       0,
			Status:        "pending",
		})
	}

	return schedule
}

// roundMoney rounds a value to 2 decimal places (kopecks).
func roundMoney(v float64) float64 {
	return math.Round(v*100) / 100
}
