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

// CreditHandler handles loan issuance and payment schedule retrieval.
type CreditHandler struct {
	credits *services.CreditService
	logger  *logrus.Logger
}

func NewCreditHandler(credits *services.CreditService, logger *logrus.Logger) *CreditHandler {
	return &CreditHandler{credits: credits, logger: logger}
}

// creditResponse bundles a credit and its generated schedule.
type creditResponse struct {
	Credit   models.Credit            `json:"credit"`
	Schedule []models.PaymentSchedule `json:"schedule"`
}

// CreateCredit handles POST /credits.
func (h *CreditHandler) CreateCredit(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	var req models.CreateCreditRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	credit, schedule, err := h.credits.CreateCredit(r.Context(), userID, req)
	if err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusCreated, creditResponse{Credit: *credit, Schedule: schedule})
}

// GetSchedule handles GET /credits/{creditId}/schedule.
func (h *CreditHandler) GetSchedule(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	creditID, ok := parseUUIDParam(w, mux.Vars(r)["creditId"])
	if !ok {
		return
	}

	schedule, err := h.credits.GetSchedule(r.Context(), userID, creditID)
	if err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusOK, schedule)
}

// ListAccountCredits handles GET /accounts/{accountId}/credits.
func (h *CreditHandler) ListAccountCredits(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	accountID, ok := parseUUIDParam(w, mux.Vars(r)["accountId"])
	if !ok {
		return
	}

	credits, err := h.credits.ListCredits(r.Context(), userID, accountID)
	if err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusOK, credits)
}

func (h *CreditHandler) handleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, services.ErrValidation):
		utils.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrNotFound):
		utils.WriteError(w, http.StatusNotFound, "Resource not found")
	case errors.Is(err, services.ErrForbidden):
		utils.WriteError(w, http.StatusForbidden, "Access denied")
	default:
		h.logger.WithError(err).Error("credit operation failed")
		utils.WriteError(w, http.StatusInternalServerError, "Internal server error")
	}
}
