package services

import "errors"

// Service-level errors translated by handlers into appropriate HTTP statuses.
var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrUserExists         = errors.New("user with this email or username already exists")
	ErrNotFound           = errors.New("resource not found")
	ErrForbidden          = errors.New("access to this resource is forbidden")
	ErrInsufficientFunds  = errors.New("insufficient funds")
	ErrValidation         = errors.New("validation error")
)
