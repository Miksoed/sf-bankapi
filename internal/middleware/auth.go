package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/sirupsen/logrus"

	"bankapi/internal/utils"
)

// contextKey is a private type for context keys defined in this package,
// to avoid collisions with keys defined in other packages.
type contextKey string

// UserIDKey is the context key under which the authenticated user's ID
// (parsed from the JWT subject claim) is stored.
const UserIDKey contextKey = "userID"

// AuthMiddleware validates the JWT bearer token on incoming requests,
// rejecting unauthorized requests with 401, and injects the authenticated
// user's ID into the request context for downstream handlers.
func AuthMiddleware(jwtSecret string, logger *logrus.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				utils.WriteError(w, http.StatusUnauthorized, "Authorization header required")
				return
			}

			if !strings.HasPrefix(authHeader, "Bearer ") {
				utils.WriteError(w, http.StatusUnauthorized, "Authorization header must use Bearer scheme")
				return
			}
			tokenString := strings.TrimPrefix(authHeader, "Bearer ")

			claims := &jwt.RegisteredClaims{}
			token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
				if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
					return nil, jwt.ErrSignatureInvalid
				}
				return []byte(jwtSecret), nil
			})

			if err != nil || !token.Valid {
				logger.WithError(err).Debug("invalid JWT token")
				utils.WriteError(w, http.StatusUnauthorized, "Invalid or expired token")
				return
			}

			if claims.Subject == "" {
				utils.WriteError(w, http.StatusUnauthorized, "Invalid token claims")
				return
			}

			ctx := context.WithValue(r.Context(), UserIDKey, claims.Subject)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// UserIDFromContext extracts the authenticated user's ID (as a string,
// matching the JWT subject claim) from the request context. Returns an
// empty string if not present.
func UserIDFromContext(ctx context.Context) string {
	v, ok := ctx.Value(UserIDKey).(string)
	if !ok {
		return ""
	}
	return v
}
