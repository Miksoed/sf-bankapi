package handlers

import (
	"net/http"

	"github.com/google/uuid"

	"bankapi/internal/middleware"
	"bankapi/internal/utils"
)

// getUserID extracts and parses the authenticated user's ID from the
// request context (set by AuthMiddleware). Writes a 401 response and
// returns ok=false if missing or invalid -- this should not normally
// happen for routes protected by AuthMiddleware, but is checked defensively.
func getUserID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	idStr := middleware.UserIDFromContext(r.Context())
	if idStr == "" {
		utils.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return uuid.Nil, false
	}
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.WriteError(w, http.StatusUnauthorized, "Invalid user identity")
		return uuid.Nil, false
	}
	return id, true
}

// parseUUIDParam parses a path parameter as a UUID, writing a 400 response
// and returning ok=false on failure.
func parseUUIDParam(w http.ResponseWriter, value string) (uuid.UUID, bool) {
	id, err := uuid.Parse(value)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid identifier")
		return uuid.Nil, false
	}
	return id, true
}
