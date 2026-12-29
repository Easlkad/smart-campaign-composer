package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/validation"
)

const contentRequest = `{"brief":"x","rule":{"conditions":[]},"language":"en","main_language":"tr"}`

// fakeWriter reports its progress, then returns a draft or its error.
type fakeWriter struct {
	progress []compose.ContentProgress
	err      error
}

func (f fakeWriter) Compose(
	_ context.Context, _ compose.Task, onProgress func(compose.ContentProgress) error,
) (compose.ContentDraft, error) {
	for _, progress := range f.progress {
		if err := onProgress(progress); err != nil {
			return compose.ContentDraft{}, err
		}
	}
	return compose.ContentDraft{
		Content:  content.Content{SMS: "Selam"},
		Problems: []validation.Problem{},
		Warnings: []validation.Problem{},
		Previews: []compose.Preview{},
	}, f.err
}

// Check answers with the languages as the subject.
func (f fakeWriter) Check(_ context.Context, task compose.Task, edited content.Content) (compose.ContentDraft, error) {
	edited.EmailSubject = task.Language + " of " + task.MainLanguage
	return compose.ContentDraft{Content: edited}, f.err
}

func postContent(composer ContentComposer, path, body string) *httptest.ResponseRecorder {
	router := NewRouter(Dependencies{Metrics: prometheus.NewRegistry(), Content: composer, Logger: slog.New(slog.DiscardHandler)})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	return response
}

var firstPiece = []compose.ContentProgress{{Field: "sms", Text: "Se\nlam", Length: 6, Limit: 160}}

const firstEvent = "event: progress\ndata: {\"field\":\"sms\",\"text\":\"Se\\nlam\",\"length\":6,\"limit\":160}\n\n"

func TestComposeContentStreamsProgressAndDraft(t *testing.T) {
	response := postContent(fakeWriter{progress: firstPiece}, "/content/compose", contentRequest)

	want := firstEvent + "event: draft\ndata: " +
		`{"content":{"sms":"Selam","email_subject":"","email_body":""},"sizes":null,"sms_size":{"encoding":"","parts":0},"problems":[],"warnings":[],"previews":[]}` + "\n\n"
	if got := response.Body.String(); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got := response.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("got content type %q", got)
	}
	if !response.Flushed {
		t.Error("the events were not sent immediately")
	}
}

func TestComposeContentReportsAnEarlyErrorAsStatus(t *testing.T) {
	response := postContent(fakeWriter{err: compose.ErrModelUnavailable}, "/content/compose", contentRequest)
	assertError(t, response, http.StatusBadGateway, "llm_unavailable")
}

func TestComposeContentReportsALateErrorAsEvent(t *testing.T) {
	response := postContent(fakeWriter{progress: firstPiece, err: compose.ErrRefused}, "/content/compose", contentRequest)

	want := firstEvent + "event: error\ndata: " +
		`{"code":"brief_refused","message":"the model declined to process the brief"}` + "\n\n"
	if got := response.Body.String(); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestContentEndpointsRequireTheirFields(t *testing.T) {
	for path, body := range map[string]string{
		"/content/compose": `{"brief":"x"}`,
		"/content/check":   contentRequest,
	} {
		assertError(t, postContent(fakeWriter{}, path, body), http.StatusBadRequest, "invalid_request")
	}
}

func TestCheckContentReturnsTheReview(t *testing.T) {
	const body = `{"brief":"x","rule":{"conditions":[]},"language":"en","main_language":"tr","content":{"sms":"Yeni metin","email_subject":"","email_body":""}}`

	response := postContent(fakeWriter{}, "/content/check", body)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"sms":"Yeni metin","email_subject":"en of tr"`) {
		t.Errorf("got %d %s", response.Code, response.Body)
	}
}
