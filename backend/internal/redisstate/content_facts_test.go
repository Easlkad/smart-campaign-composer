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
