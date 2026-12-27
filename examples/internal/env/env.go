package env

import (
	"os"
	"strings"
)

// String returns the value of key, or fallback if key is not set.
func String(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok {
		return val
	}
	return fallback
}

// List returns the comma-separated values of key, or fallback if key is not set.
func List(key string, fallback []string) []string {
	if val, ok := os.LookupEnv(key); ok {
		return strings.Split(val, ",")
	}
	return fallback
}
