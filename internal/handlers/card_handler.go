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

// CardHandler handles virtual card issuance, viewing and payments.
type CardHandler struct {
	cards    *services.CardService
	accounts *services.AccountService
	logger   *logrus.Logger
}

func NewCardHandler(cards *services.CardService, accounts *services.AccountService, logger *logrus.Logger) *CardHandler {
	return &CardHandler{cards: cards, accounts: accounts, logger: logger}
}

// IssueCard handles POST /cards.
func (h *CardHandler) IssueCard(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	var req models.IssueCardRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	card, err := h.cards.IssueCard(r.Context(), userID, req)
	if err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusCreated, card)
}

// GetCard handles GET /cards/{cardId}.
func (h *CardHandler) GetCard(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	cardID, ok := parseUUIDParam(w, mux.Vars(r)["cardId"])
	if !ok {
		return
	}

	card, err := h.cards.GetCard(r.Context(), userID, cardID)
	if err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusOK, card)
}

// ListAccountCards handles GET /accounts/{accountId}/cards.
func (h *CardHandler) ListAccountCards(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	accountID, ok := parseUUIDParam(w, mux.Vars(r)["accountId"])
	if !ok {
		return
	}

	cards, err := h.cards.ListCards(r.Context(), userID, accountID)
	if err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusOK, cards)
}

// PayWithCard handles POST /cards/pay.
func (h *CardHandler) PayWithCard(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	var req services.PayWithCardRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if err := h.cards.PayWithCard(r.Context(), userID, req, h.accounts); err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusOK, models.MessageResponse{Message: "Оплата прошла успешно"})
}

func (h *CardHandler) handleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, services.ErrValidation):
		utils.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrNotFound):
		utils.WriteError(w, http.StatusNotFound, "Resource not found")
	case errors.Is(err, services.ErrForbidden):
		utils.WriteError(w, http.StatusForbidden, "Access denied")
	case errors.Is(err, services.ErrInsufficientFunds):
		utils.WriteError(w, http.StatusBadRequest, "Insufficient funds")
	default:
		h.logger.WithError(err).Error("card operation failed")
		utils.WriteError(w, http.StatusInternalServerError, "Internal server error")
	}
}
