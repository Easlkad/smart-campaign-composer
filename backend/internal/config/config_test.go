package config

import (
	"errors"
	"testing"
)

func lookupIn(env map[string]string) func(string) string {
	return func(key string) string { return env[key] }
}

func TestLoadAPIUsesDefaults(t *testing.T) {
	got, err := LoadAPI(lookupIn(map[string]string{"DATABASE_URL": "postgres://db"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := API{HTTPAddr: ":8080", DatabaseURL: "postgres://db", AnthropicModel: "claude-haiku-5-5"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestLoadAPIReadsEverySetting(t *testing.T) {
	got, err := LoadAPI(lookupIn(map[string]string{
		"DATABASE_URL":      "postgres://db",
		"HTTP_ADDR":         ":9000",
		"ANTHROPIC_API_KEY": "test-key",
		"ANTHROPIC_MODEL":   "test-model",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := API{
		HTTPAddr: ":9000", DatabaseURL: "postgres://db",
		AnthropicAPIKey: "test-key", AnthropicModel: "test-model",
	}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestLoadAPIRequiresDatabaseURL(t *testing.T) {
	_, err := LoadAPI(lookupIn(nil))
	if !errors.Is(err, errMissing) {
		t.Errorf("got error %v, want %v", err, errMissing)
	}
}
