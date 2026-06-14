package handlers

import (
	"errors"
	"net/http"

	"github.com/sirupsen/logrus"

	"bankapi/internal/models"
	"bankapi/internal/services"
	"bankapi/internal/utils"
)

// AuthHandler handles user registration and authentication.
type AuthHandler struct {
	auth   *services.AuthService
	mail   *services.MailService
	logger *logrus.Logger
}

func NewAuthHandler(auth *services.AuthService, mail *services.MailService, logger *logrus.Logger) *AuthHandler {
	return &AuthHandler{auth: auth, mail: mail, logger: logger}
}

// Register handles POST /register.
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req models.RegisterRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	user, err := h.auth.Register(r.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrValidation):
			utils.WriteError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, services.ErrUserExists):
			utils.WriteError(w, http.StatusConflict, err.Error())
		default:
			h.logger.WithError(err).Error("registration failed")
			utils.WriteError(w, http.StatusInternalServerError, "Internal server error")
		}
		return
	}

	// Best-effort welcome email; failure does not block registration.
	go func() {
		if err := h.mail.SendRegistrationNotification(user.Email, user.Username); err != nil {
			h.logger.WithError(err).Warn("failed to send registration email")
		}
	}()

	utils.WriteJSON(w, http.StatusCreated, user)
}

// Login handles POST /login.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req models.LoginRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	resp, err := h.auth.Login(r.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrValidation):
			utils.WriteError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, services.ErrInvalidCredentials):
			utils.WriteError(w, http.StatusUnauthorized, err.Error())
		default:
			h.logger.WithError(err).Error("login failed")
			utils.WriteError(w, http.StatusInternalServerError, "Internal server error")
		}
		return
	}

	utils.WriteJSON(w, http.StatusOK, resp)
}
