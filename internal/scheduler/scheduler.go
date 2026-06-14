package scheduler

import (
	"context"
	"time"

	"github.com/sirupsen/logrus"

	"bankapi/internal/services"
)

// PaymentScheduler periodically processes due credit payments: debiting
// accounts, marking schedules as paid, applying penalties for insufficient
// funds, and sending email notifications.
type PaymentScheduler struct {
	credits  *services.CreditService
	interval time.Duration
	logger   *logrus.Logger
}

func NewPaymentScheduler(credits *services.CreditService, interval time.Duration, logger *logrus.Logger) *PaymentScheduler {
	return &PaymentScheduler{
		credits:  credits,
		interval: interval,
		logger:   logger,
	}
}

// Start runs the scheduler loop in the background until the given context
// is cancelled. It runs an initial pass immediately, then repeats at the
// configured interval.
func (s *PaymentScheduler) Start(ctx context.Context) {
	go func() {
		s.runOnce(ctx)

		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				s.logger.Info("payment scheduler stopped")
				return
			case <-ticker.C:
				s.runOnce(ctx)
			}
		}
	}()
}

func (s *PaymentScheduler) runOnce(ctx context.Context) {
	s.logger.Info("running scheduled credit payment processing")
	if err := s.credits.ProcessDuePayments(ctx); err != nil {
		s.logger.WithError(err).Error("scheduled payment processing failed")
	}
}
