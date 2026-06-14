package models

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	emailRegex    = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9_]{3,32}$`)
)

// User represents a row in the "users" table.
type User struct {
	ID           uuid.UUID `json:"id"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"` // never serialized to clients
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// RegisterRequest is the payload for POST /register.
type RegisterRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginRequest is the payload for POST /login.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginResponse is returned on successful authentication.
type LoginResponse struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

// Validate performs basic field validation for a registration request:
// presence checks, email format, username format and password strength.
// Uniqueness checks (email/username) are performed at the repository/service
// layer since they require a database lookup.
func (r *RegisterRequest) Validate() error {
	r.Email = strings.TrimSpace(strings.ToLower(r.Email))
	r.Username = strings.TrimSpace(r.Username)

	if r.Username == "" {
		return errors.New("username is required")
	}
	if !usernameRegex.MatchString(r.Username) {
		return errors.New("username must be 3-32 characters and contain only letters, digits and underscores")
	}

	if r.Email == "" {
		return errors.New("email is required")
	}
	if !emailRegex.MatchString(r.Email) {
		return errors.New("email has invalid format")
	}

	if err := validatePassword(r.Password); err != nil {
		return err
	}

	return nil
}

// Validate performs basic validation for a login request.
func (r *LoginRequest) Validate() error {
	r.Email = strings.TrimSpace(strings.ToLower(r.Email))

	if r.Email == "" || r.Password == "" {
		return errors.New("email and password are required")
	}
	if !emailRegex.MatchString(r.Email) {
		return errors.New("email has invalid format")
	}
	return nil
}

// validatePassword enforces a minimal password policy: at least 8 characters,
// containing at least one letter and one digit.
func validatePassword(password string) error {
	if len(password) < 8 {
		return errors.New("password must be at least 8 characters long")
	}
	if len(password) > 128 {
		return errors.New("password is too long")
	}

	hasLetter := false
	hasDigit := false
	for _, c := range password {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
			hasLetter = true
		case c >= '0' && c <= '9':
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return errors.New("password must contain at least one letter and one digit")
	}
	return nil
}
