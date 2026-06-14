package models

// ErrorResponse is the standard JSON error envelope returned by handlers.
type ErrorResponse struct {
	Error string `json:"error"`
}

// MessageResponse is a simple success message envelope.
type MessageResponse struct {
	Message string `json:"message"`
}
