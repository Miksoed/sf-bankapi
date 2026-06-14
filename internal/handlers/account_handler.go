package handlers

import (
	"errors"
	"net/http"

	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"

	"bankapi/internal/models"
	"bankapi/internal/services"
	"bankapi/internal/utils"
)

// AccountHandler handles account creation, balance operations and transfers.
type AccountHandler struct {
	accounts *services.AccountService
	logger   *logrus.Logger
}

func NewAccountHandler(accounts *services.AccountService, logger *logrus.Logger) *AccountHandler {
	return &AccountHandler{accounts: accounts, logger: logger}
}

// CreateAccount handles POST /accounts.
func (h *AccountHandler) CreateAccount(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	var req models.CreateAccountRequest
	if err := utils.DecodeJSON(r, &req); err != nil && err.Error() != "EOF" {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	account, err := h.accounts.CreateAccount(r.Context(), userID, req)
	if err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusCreated, account)
}

// GetUserAccounts handles GET /accounts.
func (h *AccountHandler) GetUserAccounts(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	accounts, err := h.accounts.ListUserAccounts(r.Context(), userID)
	if err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusOK, accounts)
}

// GetAccount handles GET /accounts/{accountId}.
func (h *AccountHandler) GetAccount(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	accountID, ok := parseUUIDParam(w, mux.Vars(r)["accountId"])
	if !ok {
		return
	}

	account, err := h.accounts.GetAccount(r.Context(), userID, accountID)
	if err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusOK, account)
}

// Deposit handles POST /accounts/{accountId}/deposit.
func (h *AccountHandler) Deposit(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	accountID, ok := parseUUIDParam(w, mux.Vars(r)["accountId"])
	if !ok {
		return
	}

	var req models.DepositRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	account, err := h.accounts.Deposit(r.Context(), userID, accountID, req)
	if err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusOK, account)
}

// Withdraw handles POST /accounts/{accountId}/withdraw.
func (h *AccountHandler) Withdraw(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	accountID, ok := parseUUIDParam(w, mux.Vars(r)["accountId"])
	if !ok {
		return
	}

	var req models.WithdrawRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	account, err := h.accounts.Withdraw(r.Context(), userID, accountID, req)
	if err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusOK, account)
}

// Transfer handles POST /transfer.
func (h *AccountHandler) Transfer(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	var req models.TransferRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if err := h.accounts.Transfer(r.Context(), userID, req); err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusOK, models.MessageResponse{Message: "Перевод выполнен успешно"})
}

// GetTransactions handles GET /accounts/{accountId}/transactions.
func (h *AccountHandler) GetTransactions(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	accountID, ok := parseUUIDParam(w, mux.Vars(r)["accountId"])
	if !ok {
		return
	}

	txs, err := h.accounts.ListTransactions(r.Context(), userID, accountID)
	if err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusOK, txs)
}

// handleError maps service-layer errors to appropriate HTTP responses.
func (h *AccountHandler) handleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, services.ErrValidation):
		utils.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrNotFound):
		utils.WriteError(w, http.StatusNotFound, "Account not found")
	case errors.Is(err, services.ErrForbidden):
		utils.WriteError(w, http.StatusForbidden, "Access denied")
	case errors.Is(err, services.ErrInsufficientFunds):
		utils.WriteError(w, http.StatusBadRequest, "Insufficient funds")
	default:
		h.logger.WithError(err).Error("account operation failed")
		utils.WriteError(w, http.StatusInternalServerError, "Internal server error")
	}
}
