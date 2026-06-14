package utils

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

// GenerateCardNumber generates a 16-digit card number that passes the Luhn
// checksum algorithm. The first 6 digits act as a fixed "BIN" (issuer
// identification number) for this bank, the next 9 digits are random,
// and the final digit is the Luhn check digit.
func GenerateCardNumber() (string, error) {
	const bin = "440000" // example Visa-like BIN for this bank
	const accountDigits = 9

	digits := make([]int, 0, 16)
	for _, c := range bin {
		digits = append(digits, int(c-'0'))
	}

	for i := 0; i < accountDigits; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", err
		}
		digits = append(digits, int(n.Int64()))
	}

	checkDigit := luhnCheckDigit(digits)
	digits = append(digits, checkDigit)

	result := make([]byte, len(digits))
	for i, d := range digits {
		result[i] = byte('0' + d)
	}
	return string(result), nil
}

// ValidateLuhn checks whether the given numeric string satisfies the Luhn
// checksum algorithm.
func ValidateLuhn(number string) bool {
	digits := make([]int, 0, len(number))
	for _, c := range number {
		if c < '0' || c > '9' {
			return false
		}
		digits = append(digits, int(c-'0'))
	}
	if len(digits) < 2 {
		return false
	}

	sum := 0
	parity := len(digits) % 2
	for i, d := range digits {
		if i%2 == parity {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return sum%10 == 0
}

// luhnCheckDigit computes the Luhn check digit for the given digits
// (which do not yet include the check digit).
func luhnCheckDigit(digits []int) int {
	// Append a placeholder 0 and compute the sum as if it were the check digit,
	// then derive the actual check digit that makes the total a multiple of 10.
	full := make([]int, len(digits)+1)
	copy(full, digits)
	full[len(full)-1] = 0

	sum := 0
	parity := len(full) % 2
	for i, d := range full {
		if i%2 == parity {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	checkDigit := (10 - (sum % 10)) % 10
	return checkDigit
}

// MaskCardNumber masks all but the last 4 digits of a card number, e.g.
// "4400001234567890" -> "**** **** **** 7890".
func MaskCardNumber(number string) string {
	if len(number) < 4 {
		return "****"
	}
	last4 := number[len(number)-4:]
	return fmt.Sprintf("**** **** **** %s", last4)
}
