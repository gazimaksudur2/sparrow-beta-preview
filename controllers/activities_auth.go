package controllers

import (
	"crypto/subtle"
	"strings"
)

// authorizeAPIKey reports whether the request X-Api-Key is valid.
func authorizeAPIKey(provided, expected string) bool {
	provided = strings.TrimSpace(provided)
	expected = strings.TrimSpace(expected)
	if expected == "" || provided == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}
