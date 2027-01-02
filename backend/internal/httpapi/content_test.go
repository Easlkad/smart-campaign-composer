package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"smart-campaign-composer/internal/account"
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
	router := signedInRouter(Dependencies{Metrics: prometheus.NewRegistry(), Content: composer, Logger: slog.New(slog.DiscardHandler)})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	return response
}

var firstPiece = []compose.ContentProgress{{Field: "sms", Text: "Se\nlam", Length: 6, Limit: 160}}

const firstEvent = "event: progress\ndata: {\"field\":\"sms\",\"text\":\"Se\\nlam\",\"length\":6,\"limit\":160}\n\n"

func TestComposeContentStreamsProgressAndDraft(t *testing.T) {
	response := postContent(fakeWriter{progress: firstPiece}, "/content/compose", contentRequest)

	want := firstEvent + "event: draft\ndata: " +
		`{"content":{"sms":"Selam","email_subject":"","email_body":""},"sizes":null,"sms_size":{"encoding":"","parts":0},"problems":[],"warnings":[],"previews":[],"outdated":false}` + "\n\n"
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

// fakeDecliner is a campaign service that can only decline.
type fakeDecliner struct {
	CampaignService
	declined string
	err      error
}

func (f *fakeDecliner) Decline(ctx context.Context, id string, by account.UserID, reason compose.DeclineReason) error {
	f.declined += id + " " + string(by) + " " + string(reason)
	return errors.Join(f.err, ctx.Err())
}

func TestARefusalIsRecordedForTheSavedCampaign(t *testing.T) {
	refusal := &compose.DeclinedError{Reason: "fraud"}
	saved := strings.Replace(contentRequest, "{", `{"campaign_id":"7",`, 1)

	for name, tt := range map[string]struct {
		body           string
		answer, failed error
		closed         bool
		want, wantCode string
	}{
		"saved":                     {body: saved, answer: refusal, want: "7 id of approver fraud", wantCode: "brief_refused"},
		"saved, the page is closed": {body: saved, answer: refusal, closed: true, want: "7 id of approver fraud"},
		"not saved yet":             {body: contentRequest, answer: refusal, wantCode: "brief_refused"},
		"another error":             {body: saved, answer: compose.ErrModelUnavailable, wantCode: "llm_unavailable"},
		"it cannot be recorded":     {body: saved, answer: refusal, failed: errors.New("no database"), want: "7 id of approver fraud", wantCode: "internal"},
	} {
		t.Run(name, func(t *testing.T) {
			campaigns := &fakeDecliner{err: tt.failed}
			router := signedInRouter(Dependencies{
				Metrics: prometheus.NewRegistry(), Content: fakeWriter{err: tt.answer}, Campaigns: campaigns, Logger: slog.New(slog.DiscardHandler),
			})
			ctx, closePage := context.WithCancel(t.Context())
			defer closePage()
			if tt.closed {
				closePage()
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequestWithContext(ctx, http.MethodPost, "/content/compose", strings.NewReader(tt.body)))

			if campaigns.declined != tt.want {
				t.Errorf("recorded %q, want %q", campaigns.declined, tt.want)
			}
			if !strings.Contains(response.Body.String(), tt.wantCode) {
				t.Errorf("got %s, want the code %s", response.Body, tt.wantCode)
			}
		})
	}
}
