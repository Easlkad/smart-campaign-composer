package config

import (
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"

	"smart-campaign-composer/internal/content"
)

func lookupIn(env map[string]string) func(string) string {
	return func(key string) string { return env[key] }
}

func TestLoadAPIUsesDefaults(t *testing.T) {
	got, err := LoadAPI(lookupIn(map[string]string{"DATABASE_URL": "postgres://db", "REDIS_ADDR": "redis:6379"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := API{HTTPAddr: ":8080", DatabaseURL: "postgres://db", RedisAddr: "redis:6379", LLM: LLM{AnthropicModel: "claude-haiku-5-5"}, LLMCallsPerHour: 200,
		Languages: content.Languages{"tr", "en", "de", "fr", "es", "it"}, SecureCookies: true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestLoadAPIReadsEverySetting(t *testing.T) {
	got, err := LoadAPI(lookupIn(map[string]string{
		"DATABASE_URL":       "postgres://db",
		"REDIS_ADDR":         "redis:6379",
		"HTTP_ADDR":          ":9000",
		"ANTHROPIC_API_KEY":  "test-key",
		"ANTHROPIC_MODEL":    "test-model",
		"LLM_CALLS_PER_HOUR": "7",
		"TRUSTED_SITES":      "magaza.example,www.magaza.com.tr",
		"LANGUAGES":          "tr,ar",
		"SECURE_COOKIES":     "false",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := API{
		HTTPAddr: ":9000", DatabaseURL: "postgres://db", RedisAddr: "redis:6379",
		LLM: LLM{AnthropicAPIKey: "test-key", AnthropicModel: "test-model"}, LLMCallsPerHour: 7,
		TrustedSites: content.Sites{"magaza.example", "www.magaza.com.tr"}, Languages: content.Languages{"tr", "ar"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestLoadAPIRequiresItsServices(t *testing.T) {
	for _, only := range []string{"DATABASE_URL", "REDIS_ADDR"} {
		_, err := LoadAPI(lookupIn(map[string]string{only: "set"}))
		if !errors.Is(err, errMissing) {
			t.Errorf("only %s: got error %v, want %v", only, err, errMissing)
		}
	}
}

func TestLoadAPIRefusesAnUnclearLimit(t *testing.T) {
	for _, limit := range []string{"0", "-1", "many"} {
		_, err := LoadAPI(lookupIn(map[string]string{"DATABASE_URL": "x", "REDIS_ADDR": "x", "LLM_CALLS_PER_HOUR": limit}))
		if err == nil {
			t.Errorf("accepted a limit of %q", limit)
		}
	}
}

func TestLoadAPIRefusesAnUnclearSite(t *testing.T) {
	_, err := LoadAPI(lookupIn(map[string]string{"DATABASE_URL": "x", "REDIS_ADDR": "x", "TRUSTED_SITES": "https://magaza.example"}))
	if err == nil {
		t.Error("accepted an address instead of the name of a site")
	}
}

func TestLoadMockProvider(t *testing.T) {
	got, err := LoadMockProvider(lookupIn(nil))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := (MockProvider{HTTPAddr: ":8080", Idempotent: true, Failures: true}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}

	got, err = LoadMockProvider(lookupIn(map[string]string{"PROVIDER_IDEMPOTENT": "false", "PROVIDER_FAILURES": "false"}))
	if err != nil || got.Idempotent || got.Failures {
		t.Errorf("got %+v and error %v, want both switched off", got, err)
	}
	if _, err := LoadMockProvider(lookupIn(map[string]string{"PROVIDER_IDEMPOTENT": "maybe"})); err == nil {
		t.Error("an unclear value was accepted")
	}
}

func TestLoadWorker(t *testing.T) {
	settings := map[string]string{
		"DATABASE_URL": "postgres://db", "REDIS_ADDR": "redis:6379",
		"PROVIDER_URL": "http://provider", "PROVIDER_IDEMPOTENT": "false", "TRUSTED_SITES": "magaza.example",
	}
	got, err := LoadWorker(lookupIn(settings))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := (Worker{":8080", "postgres://db", "redis:6379", "http://provider", false, content.Sites{"magaza.example"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	for _, name := range []string{"DATABASE_URL", "REDIS_ADDR", "PROVIDER_URL"} {
		incomplete := maps.Clone(settings)
		delete(incomplete, name)
		if _, err := LoadWorker(lookupIn(incomplete)); !errors.Is(err, errMissing) {
			t.Errorf("without %s: got error %v", name, err)
		}
	}
}

// Customer data goes to this address, so a strange one is a mistake.
func TestLoadWorkerChecksTheProvider(t *testing.T) {
	for address, right := range map[string]bool{
		"http://mock-provider:8080": true, "https://provider.example": true,
		"mock-provider:8080": false, "file:///etc/passwd": false, "http://": false, "https://user:secret@provider.example": false,
	} {
		_, err := LoadWorker(lookupIn(map[string]string{"DATABASE_URL": "x", "REDIS_ADDR": "x", "PROVIDER_URL": address}))
		if (err == nil) != right {
			t.Errorf("%s: got error %v", address, err)
		}
		if err != nil && strings.Contains(err.Error(), "secret") {
			t.Errorf("the error shows the password: %v", err)
		}
	}
}

func TestDemoUsersAreOffUnlessWanted(t *testing.T) {
	for value, want := range map[string]bool{"": false, "false": false, "true": true} {
		if got, err := WantsDemoUsers(lookupIn(map[string]string{"DEMO_USERS": value})); got != want || err != nil {
			t.Errorf("%q: got %t, error %v", value, got, err)
		}
	}
}

func TestLanguagesAreASetting(t *testing.T) {
	needed := map[string]string{"DATABASE_URL": "x", "REDIS_ADDR": "x"}
	got, err := LoadAPI(lookupIn(needed))
	if want := (content.Languages{"tr", "en", "de", "fr", "es", "it"}); err != nil || !reflect.DeepEqual(got.Languages, want) {
		t.Errorf("without a setting: got %q, error %v", got.Languages, err)
	}
	needed["LANGUAGES"] = "Turkish"
	if _, err := LoadAPI(lookupIn(needed)); err == nil {
		t.Error("accepted a language that is no code")
	}
}
