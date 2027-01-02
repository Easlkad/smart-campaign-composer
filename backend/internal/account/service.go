package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// IdleTime ends a session that nobody uses.
	IdleTime = time.Hour
	// SessionTime ends every session, so a stolen one is not valid forever.
	SessionTime = 12 * time.Hour

	maxAttempts   = 5
	attemptWindow = 5 * time.Minute

	// Checking a password is slow on purpose. Without these limits a flood of
	// sign-ins could take every processor.
	maxChecksAtOnce = 2
	longestQueue    = 5 * time.Second
)

// ErrNoUser comes from a Store that knows no active user with this name.
var ErrNoUser = errors.New("the user does not exist")

// Store keeps users and sessions. It sees tokens only as hashes.
type Store interface {
	// FindPassword fails with ErrNoUser, also for a user who was disabled.
	FindPassword(ctx context.Context, username string) (UserID, string, error)
	// CountAttempt returns the attempts of this window, including the new one,
	// and how long the window lasts.
	CountAttempt(ctx context.Context, username string, window time.Duration) (int, time.Duration, error)
	ForgetAttempts(ctx context.Context, username string) error
	StartSession(ctx context.Context, tokenHash []byte, user UserID, lifetime, idle time.Duration) (Session, error)
	// UseSession fails with ErrNotSignedIn when the session has ended or the
	// user was disabled. It extends the session only if asked to.
	UseSession(ctx context.Context, tokenHash []byte, idle time.Duration, extend bool) (Session, error)
	EndSession(ctx context.Context, tokenHash []byte) error
}

type Service struct {
	store  Store
	checks chan struct{}
	// nobodysHash is checked for unknown users. They would otherwise be
	// recognized by the faster answer.
	nobodysHash string
}

func NewService(store Store) (*Service, error) {
	nobodysHash, err := HashPassword(rand.Text())
	if err != nil {
		return nil, err
	}
	return &Service{store: store, checks: make(chan struct{}, maxChecksAtOnce), nobodysHash: nobodysHash}, nil
}

// SignIn returns the token of a new session. The attempt is counted before the
// password is checked, so many attempts at the same time do not help.
func (s *Service) SignIn(ctx context.Context, username, password string) (string, Session, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	attempts, retryIn, err := s.store.CountAttempt(ctx, username, attemptWindow)
	if err != nil {
		return "", Session{}, err
	}
	if attempts > maxAttempts {
		return "", Session{}, &TooManyAttemptsError{RetryIn: retryIn}
	}

	userID, err := s.authenticate(ctx, username, password)
	if err != nil {
		return "", Session{}, err
	}
	if err := s.store.ForgetAttempts(ctx, username); err != nil {
		return "", Session{}, err
	}
	token := rand.Text()
	session, err := s.store.StartSession(ctx, hashToken(token), userID, SessionTime, IdleTime)
	return token, session, err
}

func (s *Service) authenticate(ctx context.Context, username, password string) (UserID, error) {
	userID, hash, err := s.store.FindPassword(ctx, username)
	unknown := errors.Is(err, ErrNoUser)
	if err != nil && !unknown {
		return "", err
	}
	if unknown {
		hash = s.nobodysHash
	}
	right, err := s.check(ctx, hash, password)
	if err != nil {
		return "", fmt.Errorf("user %s: %w", userID, err)
	}
	if unknown || !right {
		return "", ErrWrongCredentials
	}
	return userID, nil
}

func (s *Service) check(ctx context.Context, hash, password string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, longestQueue)
	defer cancel()
	select {
	case s.checks <- struct{}{}:
		defer func() { <-s.checks }()
		return CheckPassword(hash, password)
	case <-ctx.Done():
		return false, ErrBusy
	}
}

// Use finds the session of a request, which keeps it from expiring.
func (s *Service) Use(ctx context.Context, token string) (Session, error) {
	return s.store.UseSession(ctx, hashToken(token), IdleTime, true)
}

// Check finds a session without extending it.
func (s *Service) Check(ctx context.Context, token string) (Session, error) {
	return s.store.UseSession(ctx, hashToken(token), IdleTime, false)
}

// SignOut may be repeated.
func (s *Service) SignOut(ctx context.Context, token string) error {
	return s.store.EndSession(ctx, hashToken(token))
}

// hashToken needs no salt: unlike a password, a token cannot be guessed.
func hashToken(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}
