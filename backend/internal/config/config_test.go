package config

import (
	"errors"
	"testing"
)

func lookupIn(env map[string]string) func(string) string {
	return func(key string) string { return env[key] }
}

func TestLoadAPIUsesDefaultHTTPAddr(t *testing.T) {
	got, err := LoadAPI(lookupIn(map[string]string{"DATABASE_URL": "postgres://db"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := API{HTTPAddr: ":8080", DatabaseURL: "postgres://db"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestLoadAPIReadsHTTPAddr(t *testing.T) {
	got, err := LoadAPI(lookupIn(map[string]string{
		"DATABASE_URL": "postgres://db",
		"HTTP_ADDR":    ":9000",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.HTTPAddr != ":9000" {
		t.Errorf("got HTTPAddr %q, want %q", got.HTTPAddr, ":9000")
	}
}

func TestLoadAPIRequiresDatabaseURL(t *testing.T) {
	_, err := LoadAPI(lookupIn(nil))
	if !errors.Is(err, errMissing) {
		t.Errorf("got error %v, want %v", err, errMissing)
	}
}
