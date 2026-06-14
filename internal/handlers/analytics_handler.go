package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"

	"bankapi/internal/services"
	"bankapi/internal/utils"
)

// AnalyticsHandler handles financial analytics and balance prediction endpoints.
type AnalyticsHandler struct {
	analytics *services.AnalyticsService
	logger    *logrus.Logger
}

func NewAnalyticsHandler(analytics *services.AnalyticsService, logger *logrus.Logger) *AnalyticsHandler {
	return &AnalyticsHandler{analytics: analytics, logger: logger}
}

// GetAnalytics handles GET /analytics.
func (h *AnalyticsHandler) GetAnalytics(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	result, err := h.analytics.GetAnalytics(r.Context(), userID)
	if err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusOK, result)
}

// PredictBalance handles GET /accounts/{accountId}/predict?days=N.
func (h *AnalyticsHandler) PredictBalance(w http.ResponseWriter, r *http.Request) {
	userID, ok := getUserID(w, r)
	if !ok {
		return
	}

	accountID, ok := parseUUIDParam(w, mux.Vars(r)["accountId"])
	if !ok {
		return
	}

	days := 30
	if v := r.URL.Query().Get("days"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed <= 0 {
			utils.WriteError(w, http.StatusBadRequest, "Invalid 'days' query parameter")
			return
		}
		days = parsed
	}

	result, err := h.analytics.PredictBalance(r.Context(), userID, accountID, days)
	if err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteJSON(w, http.StatusOK, result)
}

func (h *AnalyticsHandler) handleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, services.ErrValidation):
		utils.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrNotFound):
		utils.WriteError(w, http.StatusNotFound, "Account not found")
	case errors.Is(err, services.ErrForbidden):
		utils.WriteError(w, http.StatusForbidden, "Access denied")
	default:
		h.logger.WithError(err).Error("analytics operation failed")
		utils.WriteError(w, http.StatusInternalServerError, "Internal server error")
	}
}
