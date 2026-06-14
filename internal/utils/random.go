package utils

import (
	"crypto/rand"
	"math/big"
)

// RandomInt returns a cryptographically secure random integer in [0, max).
func RandomInt(max int64) (int64, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(max))
	if err != nil {
		return 0, err
	}
	return n.Int64(), nil
}
