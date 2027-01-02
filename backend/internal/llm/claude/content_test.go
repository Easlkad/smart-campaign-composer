package claude

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

// newStreamingModel talks to a local server that streams two pieces of text
// after a thinking block. An empty stopReason breaks the stream halfway.
func newStreamingModel(t *testing.T, stopReason string) (*Model, *[]byte) {
	t.Helper()
	var sent []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		send := func(event, data string) { fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data) }

		send("message_start", `{"type":"message_start","message":{"id":"msg_test","type":"message","role":"assistant","model":"test-model","content":[],"usage":{"input_tokens":1,"output_tokens":1}}}`)
		send("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`)
		send("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"hidden"}}`)
		send("content_block_stop", `{"type":"content_block_stop","index":0}`)
		send("content_block_start", `{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`)
		send("content_block_delta", `{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"{\"sms\":"}}`)
		send("content_block_delta", `{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"\"Selam\"}"}}`)
		if stopReason == "" {
			send("error", `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`)
			return
		}
		send("content_block_stop", `{"type":"content_block_stop","index":1}`)
		send("message_delta", `{"type":"message_delta","delta":{"stop_reason":"`+stopReason+`"},"usage":{"output_tokens":5}}`)
		send("message_stop", `{"type":"message_stop"}`)
	}))
	t.Cleanup(server.Close)
	return New("test-key", "test-model", ignoredUsage{}, slog.New(slog.DiscardHandler), option.WithBaseURL(server.URL)), &sent
}

func TestWriteContentPassesOnOnlyTheAnswerText(t *testing.T) {
	model, sent := newStreamingModel(t, "end_turn")

	request := compose.ContentRequest{
		Brief:    "%30 indirim",
		Language: "en",
		Rule:     segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Ankara"}}}},
	}
	var pieces []string
	err := model.WriteContent(t.Context(), request, func(piece string) error {
		pieces = append(pieces, piece)
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := []string{`{"sms":`, `"Selam"}`}; !slices.Equal(pieces, want) {
		t.Errorf("got pieces %q, want %q", pieces, want)
	}

	var got sentRequest
	if err := json.Unmarshal(*sent, &got); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	const want = `{"brief":"%30 indirim","audience":{"conditions":[{"cities":["Ankara"],"type":"city"}]},"language":"en"}`
	if input := got.Messages[0].Content[0].Text; input != want {
		t.Errorf("got input %s, want %s", input, want)
	}
	// The model writes the fields in this order: it decides first whether to
	// write at all, and the short SMS appears before the email.
	body := string(*sent)
	places := []int{strings.Index(body, `"declined":{`), strings.Index(body, `"sms":{`), strings.Index(body, `"email_body":{`)}
	if places[0] < 0 || !slices.IsSorted(places) {
		t.Errorf("the fields of the schema are at %v", places)
	}
}

func TestOnlyTextBLearnsAboutTheTest(t *testing.T) {
	request := compose.ContentRequest{Brief: "brief", Language: "tr"}
	for _, alternative := range []*compose.Alternative{nil, {Angle: content.Urgency, Original: content.Content{SMS: "Metin A"}}} {
		model, sent := newStreamingModel(t, "end_turn")
		request.Alternative = alternative
		if err := model.WriteContent(t.Context(), request, func(string) error { return nil }); err != nil {
			t.Fatal(err)
		}
		wanted := alternative != nil
		for _, part := range []string{"A/B test", `\"angle\":\"urgency\"`, `\"sms\":\"Metin A\"`} {
			if strings.Contains(string(*sent), part) != wanted {
				t.Errorf("with alternative %t: %s is in the request: %t", wanted, part, !wanted)
			}
		}
	}
}

func TestWriteContentReportsHowTheStreamEnded(t *testing.T) {
	for stopReason, want := range map[string]error{
		"refusal":    compose.ErrRefused,
		"max_tokens": compose.ErrUnusableAnswer,
		"":           compose.ErrModelUnavailable,
	} {
		t.Run(stopReason, func(t *testing.T) {
			model, _ := newStreamingModel(t, stopReason)
			err := model.WriteContent(t.Context(), compose.ContentRequest{Brief: "brief"}, func(string) error { return nil })
			if !errors.Is(err, want) {
				t.Errorf("got error %v, want %v", err, want)
			}
		})
	}
}

func TestOnlyTextsWithInstructionsLearnAboutThem(t *testing.T) {
	request := compose.ContentRequest{Brief: "brief", Language: "tr"}
	for _, instructions := range [][]compose.WrittenInstruction{nil, {{Text: "Kısalt", Channels: []compose.Channel{compose.SMS}}}} {
		model, sent := newStreamingModel(t, "end_turn")
		request.Instructions = instructions
		if err := model.WriteContent(t.Context(), request, func(string) error { return nil }); err != nil {
			t.Fatal(err)
		}
		wanted := instructions != nil
		for _, part := range []string{"wishes that the marketer had", `\"instructions\":[{\"text\":\"Kısalt\",\"channels\":[\"sms\"]}]`} {
			if strings.Contains(string(*sent), part) != wanted {
				t.Errorf("with instructions %t: %s is in the request: %t", wanted, part, !wanted)
			}
		}
	}
}
