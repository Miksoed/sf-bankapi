package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"

	"bankapi/internal/models"
	"bankapi/internal/repositories"
)

// AnalyticsService computes financial analytics for a user: monthly
// income/expense statistics, credit load analysis, and balance forecasts.
type AnalyticsService struct {
	accounts     *repositories.AccountRepository
	transactions *repositories.TransactionRepository
	credits      *repositories.CreditRepository
	maxPredict   int
	logger       *logrus.Logger
}

func NewAnalyticsService(
	accounts *repositories.AccountRepository,
	transactions *repositories.TransactionRepository,
	credits *repositories.CreditRepository,
	maxPredictDays int,
	logger *logrus.Logger,
) *AnalyticsService {
	return &AnalyticsService{
		accounts:     accounts,
		transactions: transactions,
		credits:      credits,
		maxPredict:   maxPredictDays,
		logger:       logger,
	}
}

// incomeTypes are transaction types that increase an account's balance.
var incomeTypes = []models.TransactionType{
	models.TxDeposit,
	models.TxTransferIn,
}

// expenseTypes are transaction types that decrease an account's balance.
var expenseTypes = []models.TransactionType{
	models.TxWithdrawal,
	models.TxTransferOut,
	models.TxCreditPayment,
	models.TxPenalty,
}

// GetAnalytics returns aggregated income/expense statistics for the last
// month, plus credit load analysis, for all accounts owned by the user.
func (s *AnalyticsService) GetAnalytics(ctx context.Context, userID uuid.UUID) (*models.AnalyticsResponse, error) {
	accounts, err := s.accounts.ListByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("listing accounts: %w", err)
	}

	periodEnd := time.Now()
	periodStart := periodEnd.AddDate(0, -1, 0)

	var totalIncome, totalExpense, totalBalance, totalCreditLoad float64
	activeCredits := 0

	for _, account := range accounts {
		totalBalance += account.Balance

		income, err := s.transactions.SumByTypeInPeriod(ctx, account.ID, incomeTypes, periodStart, periodEnd)
		if err != nil {
			return nil, err
		}
		expense, err := s.transactions.SumByTypeInPeriod(ctx, account.ID, expenseTypes, periodStart, periodEnd)
		if err != nil {
			return nil, err
		}

		totalIncome += income
		totalExpense += expense

		credits, err := s.credits.ListActiveByAccountID(ctx, account.ID)
		if err != nil {
			return nil, err
		}

		for _, c := range credits {
			activeCredits++
			schedule, err := s.credits.ListScheduleByCreditID(ctx, c.ID)
			if err != nil {
				return nil, err
			}
			for _, p := range schedule {
				if p.Status == "pending" || p.Status == "overdue" {
					totalCreditLoad += p.AmountDue + p.Penalty
				}
			}
		}
	}

	var creditLoadRatio float64
	if totalBalance > 0 {
		creditLoadRatio = totalCreditLoad / totalBalance
	} else if totalCreditLoad > 0 {
		creditLoadRatio = 1
	}

	return &models.AnalyticsResponse{
		PeriodStart:     periodStart,
		PeriodEnd:       periodEnd,
		TotalIncome:     totalIncome,
		TotalExpense:    totalExpense,
		NetChange:       totalIncome - totalExpense,
		CreditLoad:      roundMoney(totalCreditLoad),
		CreditLoadRatio: creditLoadRatio,
		ActiveCredits:   activeCredits,
	}, nil
}

// PredictBalance projects the balance of a given account `days` into the
// future, taking into account scheduled (pending) credit payments due
// within that horizon. The prediction is a simple model: current balance
// minus the sum of all pending/overdue scheduled payments due before each
// future date.
func (s *AnalyticsService) PredictBalance(ctx context.Context, userID, accountID uuid.UUID, days int) ([]models.BalancePredictionPoint, error) {
	if days <= 0 {
		return nil, fmt.Errorf("%w: days must be greater than zero", ErrValidation)
	}
	if days > s.maxPredict {
		return nil, fmt.Errorf("%w: maximum prediction period is %d days", ErrValidation, s.maxPredict)
	}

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

	now := time.Now()
	result := make([]models.BalancePredictionPoint, 0, days)

	runningBalance := account.Balance

	for d := 1; d <= days; d++ {
		date := now.AddDate(0, 0, d)
		dayStart := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, date.Location())
		dayEnd := dayStart.AddDate(0, 0, 1)

		outflow, err := s.transactions.ScheduledOutflowsInPeriod(ctx, accountID, dayStart, dayEnd)
		if err != nil {
			return nil, err
		}

		runningBalance -= outflow
		if runningBalance < 0 {
			runningBalance = 0
		}

		result = append(result, models.BalancePredictionPoint{
			Date:    dayStart,
			Balance: roundMoney(runningBalance),
		})
	}

	return result, nil
}
