package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"golang.org/x/crypto/bcrypt"

	"bankapi/internal/models"
	"bankapi/internal/repositories"
	"bankapi/internal/utils"
)

// CardService implements virtual card issuance and retrieval, with card
// numbers and expiry dates encrypted using PGP and verified using HMAC,
// and CVV codes hashed using bcrypt.
type CardService struct {
	cards         *repositories.CardRepository
	accounts      *repositories.AccountRepository
	pgpPassphrase string
	hmacSecret    []byte
	logger        *logrus.Logger
}

func NewCardService(cards *repositories.CardRepository, accounts *repositories.AccountRepository, pgpPassphrase, hmacSecret string, logger *logrus.Logger) *CardService {
	return &CardService{
		cards:         cards,
		accounts:      accounts,
		pgpPassphrase: pgpPassphrase,
		hmacSecret:    []byte(hmacSecret),
		logger:        logger,
	}
}

// IssueCard generates a new virtual card for the given account. The card
// number is generated using the Luhn algorithm, a random CVV is generated,
// and a default 3-year expiry is set. Card number and expiry are encrypted
// with PGP; an HMAC of the card number is stored for integrity checks; the
// CVV is hashed with bcrypt.
func (s *CardService) IssueCard(ctx context.Context, userID uuid.UUID, req models.IssueCardRequest) (*models.CardResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}

	account, err := s.accounts.GetByID(ctx, req.AccountID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if account.UserID != userID {
		return nil, ErrForbidden
	}

	cardNumber, err := utils.GenerateCardNumber()
	if err != nil {
		return nil, fmt.Errorf("generating card number: %w", err)
	}
	if !utils.ValidateLuhn(cardNumber) {
		return nil, errors.New("generated card number failed Luhn validation")
	}

	expiry := time.Now().AddDate(3, 0, 0).Format("01/06") // MM/YY

	cvv, err := generateCVV()
	if err != nil {
		return nil, fmt.Errorf("generating CVV: %w", err)
	}

	encNumber, err := utils.EncryptPGP(cardNumber, s.pgpPassphrase)
	if err != nil {
		return nil, fmt.Errorf("encrypting card number: %w", err)
	}
	encExpiry, err := utils.EncryptPGP(expiry, s.pgpPassphrase)
	if err != nil {
		return nil, fmt.Errorf("encrypting expiry date: %w", err)
	}

	cvvHash, err := bcrypt.GenerateFromPassword([]byte(cvv), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hashing CVV: %w", err)
	}

	hmacDigest := utils.ComputeHMAC(cardNumber, s.hmacSecret)

	card := &models.Card{
		AccountID:      req.AccountID,
		CardNumberEnc:  encNumber,
		CardNumberHMAC: hmacDigest,
		ExpiryEnc:      encExpiry,
		CVVHash:        string(cvvHash),
		CardholderName: req.CardholderName,
	}

	if err := s.cards.Create(ctx, card); err != nil {
		s.logger.WithError(err).Error("creating card failed")
		return nil, err
	}

	s.logger.WithFields(logrus.Fields{
		"card_id":    card.ID,
		"account_id": req.AccountID,
	}).Info("card issued")

	return &models.CardResponse{
		ID:             card.ID,
		AccountID:      card.AccountID,
		CardNumber:     cardNumber,
		ExpiryDate:     expiry,
		CVV:            cvv,
		CardholderName: card.CardholderName,
		CreatedAt:      card.CreatedAt,
	}, nil
}

// GetCard fetches a card and decrypts its number and expiry for display to
// the owning user. Verifies HMAC integrity of the decrypted card number.
func (s *CardService) GetCard(ctx context.Context, userID, cardID uuid.UUID) (*models.CardResponse, error) {
	card, err := s.cards.GetByID(ctx, cardID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	account, err := s.accounts.GetByID(ctx, card.AccountID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if account.UserID != userID {
		return nil, ErrForbidden
	}

	cardNumber, err := utils.DecryptPGP(card.CardNumberEnc, s.pgpPassphrase)
	if err != nil {
		s.logger.WithError(err).Error("decrypting card number failed")
		return nil, fmt.Errorf("decrypting card number: %w", err)
	}

	if !utils.VerifyHMAC(cardNumber, card.CardNumberHMAC, s.hmacSecret) {
		s.logger.WithField("card_id", cardID).Error("card number HMAC verification failed")
		return nil, errors.New("card data integrity check failed")
	}

	expiry, err := utils.DecryptPGP(card.ExpiryEnc, s.pgpPassphrase)
	if err != nil {
		s.logger.WithError(err).Error("decrypting card expiry failed")
		return nil, fmt.Errorf("decrypting card expiry: %w", err)
	}

	return &models.CardResponse{
		ID:             card.ID,
		AccountID:      card.AccountID,
		CardNumber:     cardNumber,
		ExpiryDate:     expiry,
		CardholderName: card.CardholderName,
		CreatedAt:      card.CreatedAt,
	}, nil
}

// ListCards returns masked card listings for all cards belonging to an
// account owned by the requesting user.
func (s *CardService) ListCards(ctx context.Context, userID, accountID uuid.UUID) ([]models.CardListItem, error) {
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

	cards, err := s.cards.ListByAccountID(ctx, accountID)
	if err != nil {
		return nil, err
	}

	result := make([]models.CardListItem, 0, len(cards))
	for _, c := range cards {
		cardNumber, err := utils.DecryptPGP(c.CardNumberEnc, s.pgpPassphrase)
		if err != nil {
			s.logger.WithError(err).WithField("card_id", c.ID).Warn("failed to decrypt card number for listing")
			continue
		}
		expiry, err := utils.DecryptPGP(c.ExpiryEnc, s.pgpPassphrase)
		if err != nil {
			s.logger.WithError(err).WithField("card_id", c.ID).Warn("failed to decrypt card expiry for listing")
			continue
		}

		result = append(result, models.CardListItem{
			ID:             c.ID,
			AccountID:      c.AccountID,
			MaskedNumber:   utils.MaskCardNumber(cardNumber),
			ExpiryDate:     expiry,
			CardholderName: c.CardholderName,
			CreatedAt:      c.CreatedAt,
		})
	}

	return result, nil
}

// PayWithCard processes a payment from the account associated with the
// given card. Verifies card ownership and CVV before debiting funds.
type PayWithCardRequest struct {
	CardID uuid.UUID `json:"card_id"`
	CVV    string    `json:"cvv"`
	Amount float64   `json:"amount"`
}

func (s *CardService) PayWithCard(ctx context.Context, userID uuid.UUID, req PayWithCardRequest, accountSvc *AccountService) error {
	if req.CardID == uuid.Nil {
		return fmt.Errorf("%w: card_id is required", ErrValidation)
	}
	if req.Amount <= 0 {
		return fmt.Errorf("%w: amount must be greater than zero", ErrValidation)
	}
	if len(req.CVV) != 3 {
		return fmt.Errorf("%w: cvv must be 3 digits", ErrValidation)
	}

	card, err := s.cards.GetByID(ctx, req.CardID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}

	account, err := s.accounts.GetByID(ctx, card.AccountID)
	if err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	if account.UserID != userID {
		return ErrForbidden
	}

	if err := bcrypt.CompareHashAndPassword([]byte(card.CVVHash), []byte(req.CVV)); err != nil {
		return fmt.Errorf("%w: invalid CVV", ErrValidation)
	}

	_, err = accountSvc.Withdraw(ctx, userID, account.ID, models.WithdrawRequest{Amount: req.Amount})
	return err
}

// generateCVV produces a random 3-digit CVV code, zero-padded.
func generateCVV() (string, error) {
	n, err := utils.RandomInt(1000)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%03d", n), nil
}
