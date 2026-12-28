// Package config reads process settings from environment variables.
package config

import (
	"errors"
	"fmt"
)

const defaultHTTPAddr = ":8080"

var errMissing = errors.New("required environment variable is not set")

// API holds the settings of the api process.
type API struct {
	HTTPAddr    string
	DatabaseURL string
}

// LoadAPI takes the lookup function as a parameter so that tests
// do not have to change the real process environment.
func LoadAPI(getenv func(string) string) (API, error) {
	databaseURL := getenv("DATABASE_URL")
	if databaseURL == "" {
		return API{}, fmt.Errorf("DATABASE_URL: %w", errMissing)
	}

	httpAddr := getenv("HTTP_ADDR")
	if httpAddr == "" {
		httpAddr = defaultHTTPAddr
	}

	return API{HTTPAddr: httpAddr, DatabaseURL: databaseURL}, nil
}
