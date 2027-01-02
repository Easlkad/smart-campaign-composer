package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"smart-campaign-composer/internal/account"
)

// fakeAccounts knows the token "marketer" and the token "approver".
type fakeAccounts struct {
	signInErr error
	// endsAfter is the number of checks that still find the session.
	endsAfter int
	checks    int
	// uses is the number of requests that have extended the session.
	uses      int
	signedOut []string
}

func (f *fakeAccounts) SignIn(_ context.Context, username, _ string) (string, account.Session, error) {
	if f.signInErr != nil {
		return "", account.Session{}, f.signInErr
	}
	session, err := f.find(username)
	return username, session, err
}

func (f *fakeAccounts) Use(_ context.Context, token string) (account.Session, error) {
	f.uses++
	return f.find(token)
}

func (f *fakeAccounts) find(token string) (account.Session, error) {
	role := account.Role(token)
	if role != account.Marketer && role != account.Approver {
		return account.Session{}, account.ErrNotSignedIn
	}
	user := account.User{ID: account.UserID("id of " + token), Username: token, Name: "Ada", Role: role}
	return account.Session{User: user, ExpiresAt: time.Unix(0, 0).UTC()}, nil
}

func (f *fakeAccounts) Check(_ context.Context, token string) (account.Session, error) {
	f.checks++
	if f.endsAfter > 0 && f.checks > f.endsAfter {
		return account.Session{}, account.ErrNotSignedIn
	}
	return f.find(token)
}

func (f *fakeAccounts) SignOut(_ context.Context, token string) error {
	f.signedOut = append(f.signedOut, token)
	return nil
}

// signedInRouter is for tests that are not about users. An approver sends
// every request.
func signedInRouter(deps Dependencies) http.Handler {
	deps.Accounts = &fakeAccounts{}
	router := NewRouter(deps)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		signIn(r, account.Approver)
		router.ServeHTTP(w, r)
	})
}

func signIn(r *http.Request, role account.Role) {
	r.AddCookie(&http.Cookie{Name: "campaign_session", Value: string(role)})
}

func accessDependencies(accounts AccountService) Dependencies {
	return Dependencies{
		Accounts: accounts, Campaigns: fakeCampaigns{}, Metrics: prometheus.NewRegistry(), Logger: slog.New(slog.DiscardHandler),
	}
}

func serve(deps Dependencies, r *http.Request) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	NewRouter(deps).ServeHTTP(response, r)
	return response
}

func expectFailure(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body apiError
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != status || body.Code != code {
		t.Errorf("got status %d and %q, want %d and %q", response.Code, body.Code, status, code)
	}
}

func TestOnlyTheseRoutesNeedNoSession(t *testing.T) {
	open := map[string]bool{
		"GET /health/live": true, "GET /health/ready": true, "GET /metrics": true, "POST /session": true, "DELETE /session": true,
	}
	for _, route := range listRoutes(accessDependencies(&fakeAccounts{})) {
		if open[route.pattern] {
			continue
		}
		method, path, _ := strings.Cut(strings.ReplaceAll(route.pattern, "{id}", "7"), " ")
		for name, token := range map[string]string{"no": "", "an unknown": "forged"} {
			request := httptest.NewRequest(method, path, strings.NewReader("{}"))
			if token != "" {
				signIn(request, account.Role(token))
			}
			response := serve(accessDependencies(&fakeAccounts{}), request)
			if response.Code != http.StatusUnauthorized {
				t.Errorf("%s with %s session: got status %d", route.pattern, name, response.Code)
			}
		}
	}
}

// What an open page repeats by itself must not count as somebody being there.
func TestAForgottenPageDoesNotExtendTheSession(t *testing.T) {
	for path, extends := range map[string]bool{
		"/session": false, "/campaigns": false, "/campaigns/search": false, "/campaigns/7/progress": false, "/campaigns/creators": true, "/reports/now": true, "/reports/summary": true, "/campaigns/7": true, "/info": true,
	} {
		accounts := &fakeAccounts{}
		deps := accessDependencies(accounts)
		deps.Progress, deps.Reports = &fakeProgress{finishAt: 1}, fakeReports{}
		request := httptest.NewRequest(http.MethodGet, path, nil)
		signIn(request, account.Marketer)
		if response := serve(deps, request); response.Code != http.StatusOK || (accounts.uses > 0) != extends {
			t.Errorf("%s: status %d, extended %d times, want %t", path, response.Code, accounts.uses, extends)
		}
	}
}

func TestWhoMayApproveAndStop(t *testing.T) {
	for _, tt := range []struct {
		role       account.Role
		path, body string
		status     int
		// by is the field that must name the user.
		by string
	}{
		{account.Marketer, "/campaigns/7/request-approval", `{"version":1}`, http.StatusOK, "approval_requested_by"},
		{account.Marketer, "/campaigns/7/approve", `{"version":1}`, http.StatusForbidden, ""},
		{account.Approver, "/campaigns/7/approve", `{"version":1}`, http.StatusOK, "approved_by"},
		{account.Marketer, "/campaigns/7/stop", "", http.StatusOK, "stopped_by"},
		{account.Approver, "/campaigns/7/stop", "", http.StatusOK, "stopped_by"},
	} {
		request := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(tt.body))
		signIn(request, tt.role)
		response := serve(accessDependencies(&fakeAccounts{}), request)
		if response.Code != tt.status {
			t.Errorf("%s by %s: got status %d, want %d", tt.path, tt.role, response.Code, tt.status)
		}
		if tt.status == http.StatusForbidden {
			expectFailure(t, response, tt.status, "not_allowed")
			continue
		}
		if want := `"` + tt.by + `":{"username":"id of ` + string(tt.role); !strings.Contains(response.Body.String(), want) {
			t.Errorf("%s by %s: %s does not name the user", tt.path, tt.role, response.Body)
		}
	}
}

func TestOtherSitesCannotChangeAnything(t *testing.T) {
	for _, tt := range []struct {
		name, header, value string
		refused             bool
	}{
		{"our own page", "Sec-Fetch-Site", "same-origin", false},
		{"no browser", "", "", false},
		{"another site", "Sec-Fetch-Site", "cross-site", true},
		{"another program on localhost", "Sec-Fetch-Site", "same-site", true},
		{"an old browser on another site", "Origin", "https://other.example", true},
		{"an old browser on our own page", "Origin", "http://example.com", false},
	} {
		for _, path := range []string{"/session", "/campaigns/7/stop"} {
			request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"username":"approver","password":"x"}`))
			signIn(request, account.Approver)
			if tt.header != "" {
				request.Header.Set(tt.header, tt.value)
			}
			response := serve(accessDependencies(&fakeAccounts{}), request)
			if tt.refused {
				expectFailure(t, response, http.StatusForbidden, "cross_origin")
			} else if response.Code != http.StatusOK {
				t.Errorf("%s, %s: got status %d", tt.name, path, response.Code)
			}
		}
	}
}

func TestAStreamEndsWithItsSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		accounts := &fakeAccounts{endsAfter: 2}
		deps := accessDependencies(accounts)
		deps.Progress = &fakeProgress{finishAt: 1000}
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/campaigns/7/progress", nil)
		signIn(request, account.Marketer)

		startedAt := time.Now()
		serve(deps, request)
		// The first check opens the stream, the second finds the session still there.
		if passed := time.Since(startedAt); passed != 2*sessionCheckInterval {
			t.Errorf("the stream ended after %s", passed)
		}
	})
}

func TestSignIn(t *testing.T) {
	for _, secure := range []bool{false, true} {
		accounts := &fakeAccounts{}
		deps := accessDependencies(accounts)
		deps.SecureCookies = secure
		name := sessionCookie{secure: secure}.name()
		request := httptest.NewRequest(http.MethodPost, "/session", strings.NewReader(`{"username":"marketer","password":"x"}`))
		request.AddCookie(&http.Cookie{Name: name, Value: "old"})
		response := serve(deps, request)

		want := `{"user":{"username":"marketer","name":"Ada","role":"marketer","can_approve":false},"expires_at":"1970-01-01T00:00:00Z"}`
		if got := strings.TrimSpace(response.Body.String()); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
		cookies := response.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatalf("got %d cookies", len(cookies))
		}
		cookie := cookies[0]
		if cookie.Name != name || cookie.Value != "marketer" || cookie.Path != "/" || cookie.MaxAge != 12*60*60 ||
			!cookie.HttpOnly || cookie.Secure != secure || cookie.SameSite != http.SameSiteStrictMode {
			t.Errorf("got cookie %+v", cookie)
		}
		if len(accounts.signedOut) != 1 || accounts.signedOut[0] != "old" {
			t.Errorf("ended %v, want the session from before", accounts.signedOut)
		}
	}
}

func TestFailedSignIn(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		err        error
		status     int
		code       string
	}{
		{"wrong", `{"username":"a","password":"b"}`, account.ErrWrongCredentials, http.StatusUnauthorized, "wrong_credentials"},
		{"busy", `{"username":"a","password":"b"}`, account.ErrBusy, http.StatusServiceUnavailable, "sign_in_busy"},
		{"too often", `{"username":"a","password":"b"}`, &account.TooManyAttemptsError{RetryIn: 1500 * time.Millisecond}, http.StatusTooManyRequests, "too_many_attempts"},
		{"no database", `{"username":"a","password":"b"}`, errors.New("down"), http.StatusInternalServerError, "internal"},
		{"no password", `{"username":"a"}`, nil, http.StatusBadRequest, "invalid_request"},
		{"a huge password", `{"username":"a","password":"` + strings.Repeat("x", 201) + `"}`, nil, http.StatusBadRequest, "invalid_request"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/session", strings.NewReader(tt.body))
			response := serve(accessDependencies(&fakeAccounts{signInErr: tt.err}), request)
			expectFailure(t, response, tt.status, tt.code)
			if len(response.Result().Cookies()) != 0 {
				t.Error("got a cookie")
			}
			if tt.code == "too_many_attempts" && (response.Header().Get("Retry-After") != "2" || !strings.Contains(response.Body.String(), `"retry_in_seconds":2`)) {
				t.Errorf("got %v and %s, want 2 seconds", response.Header(), response.Body)
			}
		})
	}
}

func TestSignOutRemovesTheCookie(t *testing.T) {
	accounts := &fakeAccounts{}
	request := httptest.NewRequest(http.MethodDelete, "/session", nil)
	signIn(request, account.Marketer)
	response := serve(accessDependencies(accounts), request)
	cookies := response.Result().Cookies()
	if response.Code != http.StatusNoContent || len(cookies) != 1 || cookies[0].MaxAge != -1 || len(accounts.signedOut) != 1 {
		t.Errorf("got status %d, cookies %v, ended %v", response.Code, cookies, accounts.signedOut)
	}
}

func TestShowTheSession(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/session", nil)
	signIn(request, account.Approver)
	response := serve(accessDependencies(&fakeAccounts{}), request)
	if !strings.Contains(response.Body.String(), `"can_approve":true`) || response.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("got %s with %v", response.Body, response.Header())
	}
}
