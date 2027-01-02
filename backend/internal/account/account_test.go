package account

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// fakeStore knows one user and counts attempts like the real one.
type fakeStore struct {
	mutex    sync.Mutex
	hash     string
	attempts map[string]int
	sessions int
}

func (s *fakeStore) FindPassword(_ context.Context, username string) (UserID, string, error) {
	if username != "ada" {
		return "", "", ErrNoUser
	}
	return "1", s.hash, nil
}

func (s *fakeStore) CountAttempt(_ context.Context, username string, window time.Duration) (int, time.Duration, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.attempts[username]++
	return s.attempts[username], window, nil
}

func (s *fakeStore) ForgetAttempts(_ context.Context, username string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	delete(s.attempts, username)
	return nil
}

func (s *fakeStore) StartSession(context.Context, []byte, UserID, time.Duration, time.Duration) (Session, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.sessions++
	return Session{User: User{ID: "1"}}, nil
}

func (*fakeStore) UseSession(context.Context, []byte, time.Duration, bool) (Session, error) {
	return Session{}, nil
}

func (*fakeStore) EndSession(context.Context, []byte) error { return nil }

func newTestService(t *testing.T) (*Service, *fakeStore) {
	t.Helper()
	// The real number of rounds makes every test wait for a second.
	hash, err := hashWith("secret", 1)
	if err != nil {
		t.Fatal(err)
	}
	store := &fakeStore{hash: hash, attempts: map[string]int{}}
	service, err := NewService(store)
	if err != nil {
		t.Fatal(err)
	}
	service.nobodysHash = hash
	return service, store
}

func TestPasswords(t *testing.T) {
	first, err := HashPassword("secret")
	if err != nil {
		t.Fatal(err)
	}
	second, _ := HashPassword("secret")
	if first == second || strings.Contains(first, "secret") {
		t.Errorf("the hashes %q and %q say too much", first, second)
	}
	for password, want := range map[string]bool{"secret": true, "Secret": false, "": false} {
		if got, err := CheckPassword(first, password); got != want || err != nil {
			t.Errorf("%q: got %t, error %v", password, got, err)
		}
	}
	for _, damaged := range []string{"", "secret", "pbkdf2-sha256$0$AAAA$AAAA", "pbkdf2-sha256$1$AAAA$", "md5$1$AAAA$AAAA"} {
		if right, err := CheckPassword(damaged, ""); right || err == nil {
			t.Errorf("accepted the hash %q", damaged)
		}
	}
}

func TestSignIn(t *testing.T) {
	service, _ := newTestService(t)
	first, _, err := service.SignIn(t.Context(), " ADA ", "secret")
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := service.SignIn(t.Context(), "ada", "secret")
	if err != nil || first == second || len(first) < 26 {
		t.Errorf("got tokens %q and %q, error %v", first, second, err)
	}
	// Nobody learns which of the two was wrong.
	for _, username := range []string{"ada", "nobody"} {
		if _, _, err := service.SignIn(t.Context(), username, "wrong"); err != ErrWrongCredentials {
			t.Errorf("%s: got %v", username, err)
		}
	}
}

func TestManyAttemptsAtOnceDoNotHelp(t *testing.T) {
	service, store := newTestService(t)
	var mutex sync.Mutex
	wrong, paused := 0, 0
	var guesses sync.WaitGroup
	for range 20 {
		guesses.Go(func() {
			_, _, err := service.SignIn(t.Context(), "ada", "wrong")
			tooMany, isPaused := errors.AsType[*TooManyAttemptsError](err)
			mutex.Lock()
			defer mutex.Unlock()
			if isPaused && tooMany.RetryIn == attemptWindow {
				paused++
			} else if errors.Is(err, ErrWrongCredentials) {
				wrong++
			}
		})
	}
	guesses.Wait()
	if wrong != maxAttempts || paused != 20-maxAttempts {
		t.Errorf("checked %d passwords and paused %d, want %d and %d", wrong, paused, maxAttempts, 20-maxAttempts)
	}
	// Even the right password does not end the pause.
	if _, _, err := service.SignIn(t.Context(), "ada", "secret"); err == nil || store.sessions != 0 {
		t.Errorf("signed in during the pause, error %v", err)
	}
}

func TestASuccessForgetsEarlierMistakes(t *testing.T) {
	service, _ := newTestService(t)
	for range 2 {
		for range maxAttempts - 1 {
			if _, _, err := service.SignIn(t.Context(), "ada", "wrong"); err != ErrWrongCredentials {
				t.Fatal(err)
			}
		}
		if _, _, err := service.SignIn(t.Context(), "ada", "secret"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAFloodOfSignInsDoesNotWaitForever(t *testing.T) {
	service, _ := newTestService(t)
	synctest.Test(t, func(t *testing.T) {
		service.checks = make(chan struct{}, 1)
		service.checks <- struct{}{}
		startedAt := time.Now()
		_, _, err := service.SignIn(t.Context(), "ada", "secret")
		if !errors.Is(err, ErrBusy) || time.Since(startedAt) != longestQueue {
			t.Errorf("got %v after %s", err, time.Since(startedAt))
		}
	})
}

func TestNewUsers(t *testing.T) {
	for _, demo := range DemoUsers {
		if err := demo.Validate(); err != nil || !strings.HasPrefix(demo.Username, DemoPrefix) {
			t.Errorf("%s: %v", demo.Username, err)
		}
	}
	for _, wrong := range []User{{}, {Username: "ab", Name: "A", Role: Marketer}, {Username: "Ada", Name: "A", Role: Marketer}, {Username: "ada", Name: " ", Role: Marketer}, {Username: "ada", Name: "A", Role: "admin"}} {
		if wrong.Validate() == nil {
			t.Errorf("accepted %+v", wrong)
		}
	}
}
