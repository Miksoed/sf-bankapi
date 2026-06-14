package routes

import (
	"net/http"

	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"

	"bankapi/internal/handlers"
	"bankapi/internal/middleware"
)

// Handlers bundles all HTTP handlers required to build the router.
type Handlers struct {
	Auth      *handlers.AuthHandler
	Account   *handlers.AccountHandler
	Card      *handlers.CardHandler
	Credit    *handlers.CreditHandler
	Analytics *handlers.AnalyticsHandler
}

// NewRouter builds the application's HTTP router, wiring up public routes,
// JWT-protected routes, and middleware (logging, authentication).
func NewRouter(h *Handlers, jwtSecret string, logger *logrus.Logger) *mux.Router {
	r := mux.NewRouter()
	r.Use(middleware.LoggingMiddleware(logger))

	// Health check (public).
	r.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}).Methods("GET")

	// ------------------------------------------------------------------
	// Public routes
	// ------------------------------------------------------------------
	r.HandleFunc("/register", h.Auth.Register).Methods("POST")
	r.HandleFunc("/login", h.Auth.Login).Methods("POST")

	// ------------------------------------------------------------------
	// Protected routes (require JWT)
	// ------------------------------------------------------------------
	authRouter := r.PathPrefix("/").Subrouter()
	authRouter.Use(middleware.AuthMiddleware(jwtSecret, logger))

	// Accounts
	authRouter.HandleFunc("/accounts", h.Account.CreateAccount).Methods("POST")
	authRouter.HandleFunc("/accounts", h.Account.GetUserAccounts).Methods("GET")
	authRouter.HandleFunc("/accounts/{accountId}", h.Account.GetAccount).Methods("GET")
	authRouter.HandleFunc("/accounts/{accountId}/deposit", h.Account.Deposit).Methods("POST")
	authRouter.HandleFunc("/accounts/{accountId}/withdraw", h.Account.Withdraw).Methods("POST")
	authRouter.HandleFunc("/accounts/{accountId}/transactions", h.Account.GetTransactions).Methods("GET")
	authRouter.HandleFunc("/accounts/{accountId}/predict", h.Analytics.PredictBalance).Methods("GET")

	// Transfers
	authRouter.HandleFunc("/transfer", h.Account.Transfer).Methods("POST")

	// Cards
	authRouter.HandleFunc("/cards", h.Card.IssueCard).Methods("POST")
	authRouter.HandleFunc("/cards/{cardId}", h.Card.GetCard).Methods("GET")
	authRouter.HandleFunc("/cards/pay", h.Card.PayWithCard).Methods("POST")
	authRouter.HandleFunc("/accounts/{accountId}/cards", h.Card.ListAccountCards).Methods("GET")

	// Credits
	authRouter.HandleFunc("/credits", h.Credit.CreateCredit).Methods("POST")
	authRouter.HandleFunc("/credits/{creditId}/schedule", h.Credit.GetSchedule).Methods("GET")
	authRouter.HandleFunc("/accounts/{accountId}/credits", h.Credit.ListAccountCredits).Methods("GET")

	// Analytics
	authRouter.HandleFunc("/analytics", h.Analytics.GetAnalytics).Methods("GET")

	return r
}
