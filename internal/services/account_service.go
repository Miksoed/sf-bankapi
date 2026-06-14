package services

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"

	"bankapi/internal/models"
	"bankapi/internal/repositories"
)

// AccountService implements account creation and balance operations
// (deposits, withdrawals, transfers between accounts).
type AccountService struct {
	accounts     *repositories.AccountRepository
	transactions *repositories.TransactionRepository
	logger       *logrus.Logger
}

func NewAccountService(accounts *repositories.AccountRepository, transactions *repositories.TransactionRepository, logger *logrus.Logger) *AccountService {
	return &AccountService{
		accounts:     accounts,
		transactions: transactions,
		logger:       logger,
	}
}

// CreateAccount creates a new RUB account for the given user with a randomly
// generated 20-digit account number.
func (s *AccountService) CreateAccount(ctx context.Context, userID uuid.UUID, req models.CreateAccountRequest) (*models.Account, error) {
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}

	accNumber, err := generateAccountNumber()
	if err != nil {
		return nil, fmt.Errorf("generating account number: %w", err)
	}

	account := &models.Account{
		UserID:        userID,
		Currency:      req.Currency,
		Balance:       0,
		AccountNumber: accNumber,
	}

	if err := s.accounts.Create(ctx, account); err != nil {
		s.logger.WithError(err).Error("creating account failed")
		return nil, err
	}

	s.logger.WithFields(logrus.Fields{
		"account_id": account.ID,
		"user_id":    userID,
	}).Info("account created")

	return account, nil
}

// ListUserAccounts returns all accounts belonging to a user.
func (s *AccountService) ListUserAccounts(ctx context.Context, userID uuid.UUID) ([]models.Account, error) {
	return s.accounts.ListByUserID(ctx, userID)
}

// GetAccount fetches an account by id, verifying ownership.
func (s *AccountService) GetAccount(ctx context.Context, userID, accountID uuid.UUID) (*models.Account, error) {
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
	return account, nil
}

// Deposit adds funds to an account owned by the given user.
func (s *AccountService) Deposit(ctx context.Context, userID, accountID uuid.UUID, req models.DepositRequest) (*models.Account, error) {
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}

	tx, err := s.accounts.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	account, err := s.accounts.GetByIDForUpdate(ctx, tx, accountID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if account.UserID != userID {
		return nil, ErrForbidden
	}

	newBalance := account.Balance + req.Amount
	if err := s.accounts.UpdateBalance(ctx, tx, accountID, newBalance); err != nil {
		return nil, fmt.Errorf("updating balance: %w", err)
	}

	if err := s.transactions.Create(ctx, tx, &models.Transaction{
		AccountID:   accountID,
		Type:        models.TxDeposit,
		Amount:      req.Amount,
		Description: "Пополнение баланса",
	}); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing transaction: %w", err)
	}

	account.Balance = newBalance

	s.logger.WithFields(logrus.Fields{
		"account_id": accountID,
		"amount":     req.Amount,
	}).Info("deposit processed")

	return account, nil
}

// Withdraw removes funds from an account owned by the given user, failing
// if the resulting balance would be negative.
func (s *AccountService) Withdraw(ctx context.Context, userID, accountID uuid.UUID, req models.WithdrawRequest) (*models.Account, error) {
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}

	tx, err := s.accounts.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	account, err := s.accounts.GetByIDForUpdate(ctx, tx, accountID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if account.UserID != userID {
		return nil, ErrForbidden
	}

	if account.Balance < req.Amount {
		return nil, ErrInsufficientFunds
	}

	newBalance := account.Balance - req.Amount
	if err := s.accounts.UpdateBalance(ctx, tx, accountID, newBalance); err != nil {
		return nil, fmt.Errorf("updating balance: %w", err)
	}

	if err := s.transactions.Create(ctx, tx, &models.Transaction{
		AccountID:   accountID,
		Type:        models.TxWithdrawal,
		Amount:      req.Amount,
		Description: "Списание средств",
	}); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing transaction: %w", err)
	}

	account.Balance = newBalance

	s.logger.WithFields(logrus.Fields{
		"account_id": accountID,
		"amount":     req.Amount,
	}).Info("withdrawal processed")

	return account, nil
}

// Transfer moves funds from one account to another. The source account
// must belong to the requesting user. Both account updates and the two
// transaction records are performed atomically within a single DB transaction,
// with rows locked in a consistent order to avoid deadlocks.
func (s *AccountService) Transfer(ctx context.Context, userID uuid.UUID, req models.TransferRequest) error {
	if err := req.Validate(); err != nil {
		return fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}

	tx, err := s.accounts.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	// Lock accounts in a consistent order (by UUID string comparison) to
	// avoid deadlocks when two transfers happen between the same pair of
	// accounts in opposite directions concurrently.
	firstID, secondID := req.FromAccountID, req.ToAccountID
	if firstID.String() > secondID.String() {
		firstID, secondID = secondID, firstID
	}

	first, err := s.accounts.GetByIDForUpdate(ctx, tx, firstID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	second, err := s.accounts.GetByIDForUpdate(ctx, tx, secondID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}

	var from, to *models.Account
	if first.ID == req.FromAccountID {
		from, to = first, second
	} else {
		from, to = second, first
	}

	if from.UserID != userID {
		return ErrForbidden
	}

	if from.Balance < req.Amount {
		return ErrInsufficientFunds
	}

	newFromBalance := from.Balance - req.Amount
	newToBalance := to.Balance + req.Amount

	if err := s.accounts.UpdateBalance(ctx, tx, from.ID, newFromBalance); err != nil {
		return fmt.Errorf("updating source balance: %w", err)
	}
	if err := s.accounts.UpdateBalance(ctx, tx, to.ID, newToBalance); err != nil {
		return fmt.Errorf("updating destination balance: %w", err)
	}

	toID := to.ID
	if err := s.transactions.Create(ctx, tx, &models.Transaction{
		AccountID:        from.ID,
		RelatedAccountID: &toID,
		Type:             models.TxTransferOut,
		Amount:           req.Amount,
		Description:      "Перевод средств",
	}); err != nil {
		return err
	}

	fromID := from.ID
	if err := s.transactions.Create(ctx, tx, &models.Transaction{
		AccountID:        to.ID,
		RelatedAccountID: &fromID,
		Type:             models.TxTransferIn,
		Amount:           req.Amount,
		Description:      "Перевод средств",
	}); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	s.logger.WithFields(logrus.Fields{
		"from_account": from.ID,
		"to_account":   to.ID,
		"amount":       req.Amount,
	}).Info("transfer processed")

	return nil
}

// ListTransactions returns the transaction history for an account owned by the user.
func (s *AccountService) ListTransactions(ctx context.Context, userID, accountID uuid.UUID) ([]models.Transaction, error) {
	account, err := s.GetAccount(ctx, userID, accountID)
	if err != nil {
		return nil, err
	}
	return s.transactions.ListByAccountID(ctx, account.ID, 100)
}

// generateAccountNumber produces a random 20-digit numeric account number,
// matching the typical format used by Russian banks (20-digit RUB account).
func generateAccountNumber() (string, error) {
	const length = 20
	digits := make([]byte, length)
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", err
		}
		digits[i] = byte('0' + n.Int64())
	}
	// Ensure it doesn't start with 0 for readability.
	if digits[0] == '0' {
		digits[0] = '4'
	}
	return string(digits), nil
}
