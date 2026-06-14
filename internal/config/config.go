package config

import (
	"os"
)

// Config holds all application configuration loaded from environment variables.
type Config struct {
	// HTTP
	Port string

	// Database
	DatabaseURL string

	// Auth
	JWTSecret string

	// Card encryption
	PGPPassphrase string // passphrase for PGP symmetric encryption of card data
	HMACSecret    string // secret key used for HMAC-SHA256 integrity checks

	// SMTP
	SMTPHost string
	SMTPPort int
	SMTPUser string
	SMTPPass string
	SMTPFrom string

	// Business rules
	BankMargin       float64 // margin added to CBR key rate, percentage points
	OverduePenaltyPc float64 // penalty percentage applied to overdue payments
	MaxPredictDays   int     // maximum allowed balance prediction horizon (days)

	// Scheduler
	SchedulerIntervalHours int
}

// Load reads configuration from environment variables, applying sensible
// defaults where appropriate. It does not fail if optional values are
// missing, but JWTSecret, PGPPassphrase and HMACSecret should always be
// set in production.
func Load() *Config {
	cfg := &Config{
		Port:        getEnv("PORT", "8080"),
		DatabaseURL: getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/bankapi?sslmode=disable"),

		JWTSecret: getEnv("JWT_SECRET", "change_me_in_production"),

		PGPPassphrase: getEnv("PGP_PASSPHRASE", "change_me_pgp_passphrase"),
		HMACSecret:    getEnv("HMAC_SECRET", "change_me_hmac_secret"),

		SMTPHost: getEnv("SMTP_HOST", "smtp.example.com"),
		SMTPPort: getEnvInt("SMTP_PORT", 587),
		SMTPUser: getEnv("SMTP_USER", "noreply@example.com"),
		SMTPPass: getEnv("SMTP_PASS", ""),
		SMTPFrom: getEnv("SMTP_FROM", "noreply@example.com"),

		BankMargin:       getEnvFloat("BANK_MARGIN", 5.0),
		OverduePenaltyPc: getEnvFloat("OVERDUE_PENALTY_PERCENT", 10.0),
		MaxPredictDays:   getEnvInt("MAX_PREDICT_DAYS", 365),

		SchedulerIntervalHours: getEnvInt("SCHEDULER_INTERVAL_HOURS", 12),
	}

	return cfg
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	result := 0
	neg := false
	for i, c := range v {
		if i == 0 && c == '-' {
			neg = true
			continue
		}
		if c < '0' || c > '9' {
			return fallback
		}
		result = result*10 + int(c-'0')
	}
	if neg {
		result = -result
	}
	return result
}

func getEnvFloat(key string, fallback float64) float64 {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	// minimal float parser to avoid extra imports; falls back on any error
	var intPart, fracPart float64
	var fracDiv float64 = 1
	dotSeen := false
	neg := false
	for i, c := range v {
		if i == 0 && c == '-' {
			neg = true
			continue
		}
		if c == '.' || c == ',' {
			dotSeen = true
			continue
		}
		if c < '0' || c > '9' {
			return fallback
		}
		if !dotSeen {
			intPart = intPart*10 + float64(c-'0')
		} else {
			fracDiv *= 10
			fracPart += float64(c-'0') / fracDiv
		}
	}
	result := intPart + fracPart
	if neg {
		result = -result
	}
	return result
}
