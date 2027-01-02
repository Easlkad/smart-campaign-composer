// Package config reads process settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"smart-campaign-composer/internal/content"
)

const (
	defaultHTTPAddr       = ":8080"
	defaultAnthropicModel = "claude-haiku-5-5"
	defaultLLMCalls       = 200
	defaultLanguages      = "tr,en,de,fr,es,it"
)

var errMissing = errors.New("required environment variable is not set")

// API holds the settings of the api process.
type API struct {
	HTTPAddr    string
	DatabaseURL string
	RedisAddr   string
	LLM
	// LLMCallsPerHour limits what all users together can spend.
	LLMCallsPerHour int
	// TrustedSites are the only ones that messages may link to.
	TrustedSites content.Sites
	// Languages can be chosen for the messages of a campaign.
	Languages content.Languages
	// SecureCookies is only false where the browser has no HTTPS.
	SecureCookies bool
}

// LLM selects the language model.
type LLM struct {
	// AnthropicAPIKey is empty when the mock LLM should be used.
	AnthropicAPIKey string
	AnthropicModel  string
}

func LoadLLM(getenv func(string) string) LLM {
	return LLM{
		AnthropicAPIKey: getenv("ANTHROPIC_API_KEY"),
		AnthropicModel:  valueOr(getenv("ANTHROPIC_MODEL"), defaultAnthropicModel),
	}
}

// LoadAPI takes the lookup function as a parameter so that tests
// do not have to change the real process environment.
func LoadAPI(getenv func(string) string) (API, error) {
	databaseURL, databaseErr := DatabaseURL(getenv)
	redisAddr, redisErr := required(getenv, "REDIS_ADDR")
	llmCalls, llmCallsErr := positiveOr(getenv, "LLM_CALLS_PER_HOUR", defaultLLMCalls)
	trustedSites, trustedErr := loadTrustedSites(getenv)
	languages, languagesErr := loadLanguages(getenv)
	secureCookies, secureErr := boolOr(getenv, "SECURE_COOKIES", true)
	if err := errors.Join(databaseErr, redisErr, llmCallsErr, trustedErr, languagesErr, secureErr); err != nil {
		return API{}, err
	}
	return API{
		HTTPAddr:        valueOr(getenv("HTTP_ADDR"), defaultHTTPAddr),
		DatabaseURL:     databaseURL,
		RedisAddr:       redisAddr,
		LLM:             LoadLLM(getenv),
		LLMCallsPerHour: llmCalls,
		TrustedSites:    trustedSites,
		Languages:       languages,
		SecureCookies:   secureCookies,
	}, nil
}

// WantsDemoUsers is false unless somebody asks for users with known passwords.
func WantsDemoUsers(getenv func(string) string) (bool, error) {
	return boolOr(getenv, "DEMO_USERS", false)
}

func loadTrustedSites(getenv func(string) string) (content.Sites, error) {
	sites, err := content.ParseSites(getenv("TRUSTED_SITES"))
	if err != nil {
		return nil, fmt.Errorf("TRUSTED_SITES: %w", err)
	}
	return sites, nil
}

func loadLanguages(getenv func(string) string) (content.Languages, error) {
	languages, err := content.ParseLanguages(valueOr(getenv("LANGUAGES"), defaultLanguages))
	if err != nil {
		return nil, fmt.Errorf("LANGUAGES: %w", err)
	}
	return languages, nil
}

// Worker holds the settings of the worker process.
type Worker struct {
	HTTPAddr           string
	DatabaseURL        string
	RedisAddr          string
	ProviderURL        string
	ProviderIdempotent bool
	// TrustedSites are checked again before every message.
	TrustedSites content.Sites
}

func LoadWorker(getenv func(string) string) (Worker, error) {
	databaseURL, databaseErr := DatabaseURL(getenv)
	redisAddr, redisErr := required(getenv, "REDIS_ADDR")
	providerURL, providerErr := loadProviderURL(getenv)
	idempotent, idempotentErr := ProviderIsIdempotent(getenv)
	trustedSites, trustedErr := loadTrustedSites(getenv)
	if err := errors.Join(databaseErr, redisErr, providerErr, idempotentErr, trustedErr); err != nil {
		return Worker{}, err
	}
	return Worker{
		HTTPAddr:           valueOr(getenv("HTTP_ADDR"), defaultHTTPAddr),
		DatabaseURL:        databaseURL,
		RedisAddr:          redisAddr,
		ProviderURL:        providerURL,
		ProviderIdempotent: idempotent,
		TrustedSites:       trustedSites,
	}, nil
}

// loadProviderURL is the only address that customer data is sent to.
func loadProviderURL(getenv func(string) string) (string, error) {
	value, err := required(getenv, "PROVIDER_URL")
	if err != nil {
		return "", err
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return "", errors.New("PROVIDER_URL must be an http or https address without a password")
	}
	return value, nil
}

// MockProvider holds the settings of the mock-provider process.
type MockProvider struct {
	HTTPAddr string
	// Idempotent providers recognize a message that is sent again.
	Idempotent bool
	// Failures switches random errors on.
	Failures bool
}

func LoadMockProvider(getenv func(string) string) (MockProvider, error) {
	idempotent, err := ProviderIsIdempotent(getenv)
	if err != nil {
		return MockProvider{}, err
	}
	failures, err := boolOr(getenv, "PROVIDER_FAILURES", true)
	if err != nil {
		return MockProvider{}, err
	}
	return MockProvider{
		HTTPAddr:   valueOr(getenv("HTTP_ADDR"), defaultHTTPAddr),
		Idempotent: idempotent,
		Failures:   failures,
	}, nil
}

// ProviderIsIdempotent is read by the provider and by its callers, who must
// know whether sending a message again is safe.
func ProviderIsIdempotent(getenv func(string) string) (bool, error) {
	return boolOr(getenv, "PROVIDER_IDEMPOTENT", true)
}

// DatabaseURL is needed by every process that uses the database.
func DatabaseURL(getenv func(string) string) (string, error) {
	return required(getenv, "DATABASE_URL")
}

func required(getenv func(string) string, name string) (string, error) {
	value := getenv(name)
	if value == "" {
		return "", fmt.Errorf("%s: %w", name, errMissing)
	}
	return value, nil
}

func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func boolOr(getenv func(string) string, name string, fallback bool) (bool, error) {
	value := getenv(name)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false, got %q", name, value)
	}
	return parsed, nil
}

func positiveOr(getenv func(string) string, name string, fallback int) (int, error) {
	value := getenv(name)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return 0, fmt.Errorf("%s must be a positive number, got %q", name, value)
	}
	return parsed, nil
}
