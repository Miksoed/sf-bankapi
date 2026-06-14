package utils

import (
	"encoding/json"
	"net/http"

	"bankapi/internal/models"
)

// WriteJSON writes the given value as a JSON response with the given status code.
func WriteJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError writes a standard JSON error response.
func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, models.ErrorResponse{Error: message})
}

// DecodeJSON decodes the request body into the given destination.
// Returns an error if the body is missing or malformed.
func DecodeJSON(r *http.Request, dst interface{}) error {
	if r.Body == nil {
		return errNoBody
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

var errNoBody = jsonBodyError("request body is empty")

type jsonBodyError string

func (e jsonBodyError) Error() string { return string(e) }
