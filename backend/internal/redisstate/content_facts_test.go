package redisstate

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"testing"

	"github.com/redis/go-redis/v9"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

type fakeCustomers struct {
	calls int
	err   error
}

func (c *fakeCustomers) Vocabulary(context.Context) (segment.Vocabulary, error) {
	c.calls++
	return segment.Vocabulary{Cities: []string{"Ankara"}, Categories: []string{"Ev"}}, c.err
}

func (c *fakeCustomers) LongestValues(_ context.Context, rule segment.Rule) (content.Recipient, error) {
	c.calls++
	return content.Recipient{FirstName: "Ada", City: rule.Conditions[0].(segment.City).Cities[0]}, c.err
}

func (c *fakeCustomers) SampleRecipients(_ context.Context, rule segment.Rule, readers content.Readers, _ int) ([]content.Recipient, error) {
	c.calls++
	return []content.Recipient{{FirstName: "Can", LastName: readers.Language, City: rule.Conditions[0].(segment.City).Cities[0]}}, c.err
}

func (c *fakeCustomers) HasReaders(_ context.Context, _ segment.Rule, readers content.Readers) (bool, error) {
	c.calls++
	return readers.Language != "fr", c.err
}

func livingIn(city string) segment.Rule {
	return segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{city}}}}
}

func newFacts(client *redis.Client, source *fakeCustomers) *ContentFacts {
	return NewContentFacts(client, source, slog.New(slog.DiscardHandler))
}

func TestContentFactsAreLoadedOnce(t *testing.T) {
	source := &fakeCustomers{}
	facts := newFacts(newTestClient(t), source)
	for range 3 {
		vocabulary, err := facts.Vocabulary(t.Context())
		if want := (segment.Vocabulary{Cities: []string{"Ankara"}, Categories: []string{"Ev"}}); err != nil || !reflect.DeepEqual(vocabulary, want) {
			t.Errorf("got %+v, error %v", vocabulary, err)
		}
		for _, city := range []string{"Ankara", "İzmir"} {
			longest, err := facts.LongestValues(t.Context(), livingIn(city))
			if want := (content.Recipient{FirstName: "Ada", City: city}); err != nil || longest != want {
				t.Errorf("got %+v, error %v, want %+v", longest, err, want)
			}
			for _, language := range []string{"tr", "en"} {
				readers := content.Readers{Language: language, MainLanguage: "tr"}
				samples, err := facts.SampleRecipients(t.Context(), livingIn(city), readers, 3)
				if want := []content.Recipient{{FirstName: "Can", LastName: language, City: city}}; err != nil || !reflect.DeepEqual(samples, want) {
					t.Errorf("got %+v, error %v, want %+v", samples, err, want)
				}
			}
		}
	}
	inFrenchToo := content.Readers{Language: "tr", MainLanguage: "tr", Languages: []string{"tr", "fr"}}
	if _, err := facts.SampleRecipients(t.Context(), livingIn("Ankara"), inFrenchToo, 3); err != nil || source.calls != 8 {
		t.Errorf("other languages have other readers: got %d calls, error %v", source.calls, err)
	}
	source.calls--
	if source.calls != 7 {
		t.Errorf("asked the database %d times, want once for the vocabulary and three times for each rule", source.calls)
	}
}

func TestFailuresAreNotRemembered(t *testing.T) {
	source := &fakeCustomers{err: errors.New("no database")}
	facts := newFacts(newTestClient(t), source)
	for range 2 {
		if _, err := facts.Vocabulary(t.Context()); err == nil {
			t.Error("the error was hidden")
		}
	}
}

func TestContentFactsWithoutRedis(t *testing.T) {
	client := NewClient("127.0.0.1:1")
	defer client.Close()
	if _, err := newFacts(client, &fakeCustomers{}).Vocabulary(t.Context()); err != nil {
		t.Error(err)
	}
}

func TestForgottenCustomersAreReadAgain(t *testing.T) {
	client := newTestClient(t)
	source := &fakeCustomers{}
	// Two api processes share the facts.
	first, second := newFacts(client, source), newFacts(client, source)
	readAll := func(facts *ContentFacts) {
		t.Helper()
		_, vocabularyErr := facts.Vocabulary(t.Context())
		_, longestErr := facts.LongestValues(t.Context(), livingIn("Ankara"))
		_, samplesErr := facts.SampleRecipients(t.Context(), livingIn("Ankara"), content.Readers{Language: "tr", MainLanguage: "tr"}, 3)
		if err := errors.Join(vocabularyErr, longestErr, samplesErr); err != nil {
			t.Fatal(err)
		}
	}
	for round := 1; round <= 3; round++ {
		readAll(first)
		readAll(second)
		if source.calls != 3*round {
			t.Errorf("round %d: asked the database %d times, want %d", round, source.calls, 3*round)
		}
		if err := ForgetCustomers(t.Context(), client); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range client.Keys(t.Context(), "facts:*").Val() {
		if left := client.TTL(t.Context(), key).Val(); left <= 0 || left > contentFactsKept {
			t.Errorf("%s is kept for %s", key, left)
		}
	}
}

// deletingCustomers deletes somebody while the facts are being read.
type deletingCustomers struct {
	fakeCustomers
	client *redis.Client
	city   string
}

func (c *deletingCustomers) Vocabulary(ctx context.Context) (segment.Vocabulary, error) {
	read := segment.Vocabulary{Cities: []string{c.city}}
	if c.city == "old" {
		c.city = "new"
		return read, ForgetCustomers(ctx, c.client)
	}
	return read, nil
}

func TestFactsReadDuringAChangeAreNotKept(t *testing.T) {
	client := newTestClient(t)
	facts := NewContentFacts(client, &deletingCustomers{client: client, city: "old"}, slog.New(slog.DiscardHandler))
	for _, want := range []string{"old", "new", "new"} {
		if got, err := facts.Vocabulary(t.Context()); err != nil || got.Cities[0] != want {
			t.Errorf("got %v, error %v, want %s", got.Cities, err, want)
		}
	}
}

func TestReadersAreRememberedForEachLanguage(t *testing.T) {
	source := &fakeCustomers{}
	facts := newFacts(newTestClient(t), source)
	for range 2 {
		for language, want := range map[string]bool{"tr": true, "fr": false} {
			got, err := facts.HasReaders(t.Context(), livingIn("Ankara"), content.Readers{Language: language, MainLanguage: "tr", Languages: []string{"tr", "fr"}})
			if err != nil || got != want {
				t.Errorf("%s: got %t, error %v", language, got, err)
			}
		}
	}
	if source.calls != 2 {
		t.Errorf("asked the database %d times, want twice", source.calls)
	}
}
