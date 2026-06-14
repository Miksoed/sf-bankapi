package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"bankapi/internal/config"
	"bankapi/internal/handlers"
	"bankapi/internal/repositories"
	"bankapi/internal/routes"
	"bankapi/internal/scheduler"
	"bankapi/internal/services"
)

func main() {
	cfg := config.Load()
	logger := config.NewLogger()

	// --- Database ---
	db, err := repositories.NewDB(cfg.DatabaseURL)
	if err != nil {
		logger.WithError(err).Fatal("failed to connect to database")
	}
	defer db.Close()
	logger.Info("connected to database")

	// --- Repositories ---
	userRepo := repositories.NewUserRepository(db)
	accountRepo := repositories.NewAccountRepository(db)
	cardRepo := repositories.NewCardRepository(db)
	transactionRepo := repositories.NewTransactionRepository(db)
	creditRepo := repositories.NewCreditRepository(db)

	// --- External integrations ---
	cbrClient := services.NewCBRClient(cfg.BankMargin, logger)
	mailService := services.NewMailService(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUser, cfg.SMTPPass, cfg.SMTPFrom, logger)

	// --- Services ---
	authService := services.NewAuthService(userRepo, cfg.JWTSecret, logger)
	accountService := services.NewAccountService(accountRepo, transactionRepo, logger)
	cardService := services.NewCardService(cardRepo, accountRepo, cfg.PGPPassphrase, cfg.HMACSecret, logger)
	creditService := services.NewCreditService(creditRepo, accountRepo, transactionRepo, userRepo, cbrClient, mailService, cfg.OverduePenaltyPc, logger)
	analyticsService := services.NewAnalyticsService(accountRepo, transactionRepo, creditRepo, cfg.MaxPredictDays, logger)

	// --- Handlers ---
	h := &routes.Handlers{
		Auth:      handlers.NewAuthHandler(authService, mailService, logger),
		Account:   handlers.NewAccountHandler(accountService, logger),
		Card:      handlers.NewCardHandler(cardService, accountService, logger),
		Credit:    handlers.NewCreditHandler(creditService, logger),
		Analytics: handlers.NewAnalyticsHandler(analyticsService, logger),
	}

	router := routes.NewRouter(h, cfg.JWTSecret, logger)

	// --- Scheduler ---
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	paymentScheduler := scheduler.NewPaymentScheduler(creditService, time.Duration(cfg.SchedulerIntervalHours)*time.Hour, logger)
	paymentScheduler.Start(ctx)

	// --- HTTP Server ---
	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logger.WithField("port", cfg.Port).Info("starting HTTP server")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.WithError(err).Fatal("HTTP server failed")
		}
	}()

	// --- Graceful shutdown ---
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	logger.Info("shutting down server...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.WithError(err).Error("server shutdown failed")
	}

	cancel() // stop scheduler
	logger.Info("server stopped")
}
