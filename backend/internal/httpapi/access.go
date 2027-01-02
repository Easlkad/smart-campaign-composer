package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"smart-campaign-composer/internal/account"
)

// sessionCheckInterval is how long an open stream may outlive its session.
const sessionCheckInterval = 30 * time.Second

var (
	errNotAllowed  = errors.New("your role does not allow this")
	errCrossOrigin = errors.New("the request comes from another site")
)

// access says who may use a route. Without a word it is everybody who is
// signed in, so nobody opens a new route to the world by accident.
type access int

const (
	signedIn access = iota
	// unattended is for what an open page asks for by itself. It does not keep
	// the session alive: a forgotten tab would never be signed out.
	unattended
	// watching is the same for a stream, which ends together with the session.
	watching
	approvers
	everybody
)

type route struct {
	pattern string
	access  access
	handler http.HandlerFunc
}

type sessionKey struct{}

// currentSession works behind every route that is not for everybody.
func currentSession(r *http.Request) account.Session {
	return r.Context().Value(sessionKey{}).(account.Session)
}

func currentUser(r *http.Request) account.User { return currentSession(r).User }

type guard struct {
	accounts AccountService
	cookie   sessionCookie
	logger   *slog.Logger
}

func (g guard) protect(access access, next http.HandlerFunc) http.HandlerFunc {
	if access == everybody {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		token := g.cookie.read(r)
		session, err := g.find(r.Context(), token, access)
		if err != nil {
			writeError(r.Context(), w, g.logger, err)
			return
		}
		if access == approvers && !session.User.CanApprove() {
			writeError(r.Context(), w, g.logger, errNotAllowed)
			return
		}
		ctx := context.WithValue(r.Context(), sessionKey{}, session)
		if access == watching {
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			defer cancel()
			go g.cancelWithSession(ctx, cancel, token)
		}
		// Nobody finds the answers in the browser after signing out.
		w.Header().Set("Cache-Control", "no-store")
		next(w, r.WithContext(ctx))
	}
}

func (g guard) find(ctx context.Context, token string, access access) (account.Session, error) {
	if token == "" {
		return account.Session{}, account.ErrNotSignedIn
	}
	if access == unattended || access == watching {
		return g.accounts.Check(ctx, token)
	}
	return g.accounts.Use(ctx, token)
}

// cancelWithSession goes on when the database cannot answer: the stream has the
// same problem and ends by itself if it lasts.
func (g guard) cancelWithSession(ctx context.Context, cancel context.CancelFunc, token string) {
	ticker := time.NewTicker(sessionCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := g.accounts.Check(ctx, token); errors.Is(err, account.ErrNotSignedIn) {
				cancel()
				return
			}
		}
	}
}

// refuseOtherSites protects against CSRF, in addition to the SameSite cookie:
// for the browser, all programs on localhost are the same site.
func refuseOtherSites(next http.Handler, logger *slog.Logger) http.Handler {
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(r.Context(), w, logger, errCrossOrigin)
	}))
	return protection.Handler(next)
}
