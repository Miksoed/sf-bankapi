package repositories

import "errors"

// Common repository-level errors. Services translate these into
// user-facing messages and appropriate HTTP statuses.
var (
	ErrNotFound      = errors.New("record not found")
	ErrAlreadyExists = errors.New("record already exists")
	ErrConflict      = errors.New("conflict")
)
