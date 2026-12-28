// Package config reads process settings from environment variables.
package config

import (
	"errors"
	"fmt"
)

const (
	defaultHTTPAddr       = ":8080"
	defaultAnthropicModel = "claude-haiku-5-5"
)

var errMissing = errors.New("required environment variable is not set")

// API holds the settings of the api process.
type API struct {
	HTTPAddr    string
	DatabaseURL string
	// AnthropicAPIKey is empty when the mock LLM should be used.
	AnthropicAPIKey string
	AnthropicModel  string
}

// LoadAPI takes the lookup function as a parameter so that tests
// do not have to change the real process environment.
func LoadAPI(getenv func(string) string) (API, error) {
	databaseURL, err := DatabaseURL(getenv)
	if err != nil {
		return API{}, err
	}
	return API{
		HTTPAddr:        valueOr(getenv("HTTP_ADDR"), defaultHTTPAddr),
		DatabaseURL:     databaseURL,
		AnthropicAPIKey: getenv("ANTHROPIC_API_KEY"),
		AnthropicModel:  valueOr(getenv("ANTHROPIC_MODEL"), defaultAnthropicModel),
	}, nil
}

// DatabaseURL reads the one setting that every process needs.
func DatabaseURL(getenv func(string) string) (string, error) {
	databaseURL := getenv("DATABASE_URL")
	if databaseURL == "" {
		return "", fmt.Errorf("DATABASE_URL: %w", errMissing)
	}
	return databaseURL, nil
}

func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
