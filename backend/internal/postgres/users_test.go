package postgres

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/campaign"
)

const lifetime, idle = 12 * time.Hour, time.Hour

var token = []byte("hash of a token")

func startSession(t *testing.T, users *Users) account.Session {
	t.Helper()
	session, err := users.StartSession(t.Context(), token, testUser, lifetime, idle)
	if err != nil {
		t.Fatalf("start session: %v", err)
	}
	return session
}

func expectSession(t *testing.T, users *Users, want bool) {
	t.Helper()
	_, err := users.UseSession(t.Context(), token, idle, false)
	if (err == nil) != want || (!want && !errors.Is(err, account.ErrNotSignedIn)) {
		t.Errorf("got error %v, want a session: %t", err, want)
	}
}

func TestASessionEnds(t *testing.T) {
	pool := newTestPool(t)
	users := NewUsers(pool)
	for name, end := range map[string]string{
		"nobody has used it": `UPDATE sessions SET last_used_at = now() - interval '61 minutes'`,
		"it is too old":      `UPDATE sessions SET expires_at = now()`,
	} {
		t.Run(name, func(t *testing.T) {
			if got := startSession(t, users).User; got.ID != testUser || got.Name != "Tess Tester" || !got.CanApprove() {
				t.Errorf("got %+v", got)
			}
			expectSession(t, users, true)
			execute(t, pool, end)
			expectSession(t, users, false)
			// The next sign-in of anybody removes what is over.
			startSession(t, users)
			assertRowCount(t, pool, "sessions", 1)
			if err := users.EndSession(t.Context(), token); err != nil {
				t.Error(err)
			}
			expectSession(t, users, false)
		})
	}
}

func TestUsingASessionExtendsIt(t *testing.T) {
	pool := newTestPool(t)
	users := NewUsers(pool)
	startSession(t, users)
	left := func(extend bool) time.Duration {
		session, err := users.UseSession(t.Context(), token, idle, extend)
		if err != nil {
			t.Fatal(err)
		}
		return time.Until(session.ExpiresAt).Round(time.Minute)
	}
	execute(t, pool, `UPDATE sessions SET last_used_at = now() - interval '40 minutes'`)
	if got := left(false); got != 20*time.Minute {
		t.Errorf("a check: %s left", got)
	}
	if got := left(true); got != time.Hour {
		t.Errorf("a use: %s left", got)
	}
	execute(t, pool, `UPDATE sessions SET last_used_at = now() - interval '40 minutes', expires_at = now() + interval '30 minutes'`)
	if got := left(true); got != 30*time.Minute {
		t.Errorf("near the end of every session: %s left", got)
	}
}

func TestADisabledUserIsSignedOut(t *testing.T) {
	pool := newTestPool(t)
	users := NewUsers(pool)
	startSession(t, users)
	if disabled, err := users.Disable(t.Context(), "tester"); !disabled || err != nil {
		t.Errorf("got %t, error %v", disabled, err)
	}
	expectSession(t, users, false)
	if _, _, err := users.FindPassword(t.Context(), "tester"); !errors.Is(err, account.ErrNoUser) {
		t.Errorf("got %v", err)
	}
	// A sign-in that had checked the password just before gets no session either.
	if _, err := users.StartSession(t.Context(), token, testUser, lifetime, idle); !errors.Is(err, account.ErrNotSignedIn) {
		t.Errorf("got %v", err)
	}
}

func TestANewPasswordOrRoleEndsTheSessions(t *testing.T) {
	pool := newTestPool(t)
	users := NewUsers(pool)
	startSession(t, users)
	if err := users.Save(t.Context(), account.User{Username: "tester", Name: "Tess", Role: account.Marketer}, "new"); err != nil {
		t.Fatal(err)
	}
	expectSession(t, users, false)
	if id, hash, err := users.FindPassword(t.Context(), "tester"); id != testUser || hash != "new" || err != nil {
		t.Errorf("got %s, %s, error %v", id, hash, err)
	}
	if err := users.Save(t.Context(), account.User{Username: "tester"}, "new"); !errors.Is(err, account.ErrInvalidUser) {
		t.Errorf("got %v", err)
	}
}

func TestAttemptsAreCountedTogether(t *testing.T) {
	pool := newTestPool(t)
	users := NewUsers(pool)
	count := func(username string) int {
		attempts, left, err := users.CountAttempt(t.Context(), username, time.Minute)
		if err != nil || left <= 0 || left > time.Minute {
			t.Errorf("%s left, error %v", left, err)
		}
		return attempts
	}
	var mutex sync.Mutex
	seen := map[int]bool{}
	var guesses sync.WaitGroup
	for range 20 {
		guesses.Go(func() {
			attempts := count("ada")
			mutex.Lock()
			defer mutex.Unlock()
			seen[attempts] = true
		})
	}
	guesses.Wait()
	if len(seen) != 20 {
		t.Errorf("20 attempts at once got only %d different numbers", len(seen))
	}
	if got := count("bora"); got != 1 {
		t.Errorf("another user: got %d", got)
	}
	execute(t, pool, `UPDATE sign_in_attempts SET started_at = now() - interval '61 seconds'`)
	if got := count("ada"); got != 1 {
		t.Errorf("after the window: got %d", got)
	}
	assertRowCount(t, pool, "sign_in_attempts", 1)
	if err := users.ForgetAttempts(t.Context(), "ada"); err != nil {
		t.Error(err)
	}
	assertRowCount(t, pool, "sign_in_attempts", 0)
}

func TestDemoUsersExistOnlyWhereTheyAreWanted(t *testing.T) {
	pool := newTestPool(t)
	users := NewUsers(pool)
	prepare := func(wanted bool, active int) {
		t.Helper()
		if err := users.PrepareDemo(t.Context(), wanted); err != nil {
			t.Fatal(err)
		}
		assertRowCount(t, pool, "users WHERE username LIKE 'demo-%' AND disabled_at IS NULL", active)
	}
	prepare(false, 0)
	prepare(true, 2)
	signInAs(t, pool, account.DemoUsers[1])
	prepare(true, 2)
	assertRowCount(t, pool, "sessions", 1) // Nobody was signed out.
	prepare(false, 0)
	assertRowCount(t, pool, "sessions", 0)
	assertRowCount(t, pool, "users WHERE username = 'tester' AND disabled_at IS NULL", 1)
}

func signInAs(t *testing.T, pool *pgxpool.Pool, demo account.DemoUser) {
	t.Helper()
	service, err := account.NewService(NewUsers(pool))
	if err != nil {
		t.Fatal(err)
	}
	newToken, session, err := service.SignIn(t.Context(), demo.Username, demo.Password)
	if err != nil || session.User.Role != demo.Role {
		t.Fatalf("got %+v, error %v", session, err)
	}
	if _, err := service.Use(t.Context(), newToken); err != nil {
		t.Error(err)
	}
}

func TestACampaignKnowsItsPeople(t *testing.T) {
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	const other account.UserID = "00000000-0000-7000-8000-0000000000bb"
	execute(t, pool, `INSERT INTO users (id, username, name, role, password_hash) VALUES ('`+string(other)+`', 'other', 'Other', 'approver', '')`)

	id := createCampaign(t, campaigns, everyone).ID
	for _, by := range []account.UserID{other, testUser} {
		if _, err := campaigns.Approve(t.Context(), id, by, campaign.Approval{Version: 1}); err != nil {
			t.Fatal(err)
		}
	}
	for _, by := range []account.UserID{testUser, other} {
		if _, err := campaigns.Stop(t.Context(), id, by); err != nil {
			t.Fatal(err)
		}
	}
	got, err := campaigns.Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	// The first one counts, whoever repeats it.
	if got.CreatedBy == nil || got.CreatedBy.Name != "Tess Tester" || got.ApprovedBy == nil || got.ApprovedBy.Username != "other" ||
		got.StoppedBy == nil || got.StoppedBy.Username != "tester" {
		t.Errorf("got %+v, %+v, %+v", got.CreatedBy, got.ApprovedBy, got.StoppedBy)
	}
	execute(t, pool, `UPDATE campaigns SET created_by = NULL`)
	if got, err := campaigns.Get(t.Context(), id); err != nil || got.CreatedBy != nil {
		t.Errorf("before there were users: got %+v, error %v", got.CreatedBy, err)
	}
}
