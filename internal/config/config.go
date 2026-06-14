// Package config centralises environment-variable driven configuration so
// every service reads its settings the same way.
package config

import (
	"os"
	"strconv"
)

// Get returns the value of an environment variable or a fallback default.
func Get(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

// GetInt returns an integer environment variable or a fallback default.
func GetInt(key string, fallback int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

// MustGet returns the value of a required environment variable and panics if
// it is unset — used for secrets that have no safe default.
func MustGet(key string) string {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		panic("required environment variable not set: " + key)
	}
	return v
}
