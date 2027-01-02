package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"smart-campaign-composer/internal/account"
)

// maxCredential is far above every real name or password.
const maxCredential = 200

type AccountService interface {
	SignIn(ctx context.Context, username, password string) (token string, session account.Session, err error)
	// Use extends the session, Check does not.
	Use(ctx context.Context, token string) (account.Session, error)
	Check(ctx context.Context, token string) (account.Session, error)
	SignOut(ctx context.Context, token string) error
}

// sessionCookie is out of reach for scripts and for other sites.
type sessionCookie struct{ secure bool }

// name has a prefix with which browsers accept the cookie only over HTTPS and
// from this host itself.
func (c sessionCookie) name() string {
	if c.secure {
		return "__Host-campaign_session"
	}
	return "campaign_session"
}

func (c sessionCookie) read(r *http.Request) string {
	cookie, err := r.Cookie(c.name())
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (c sessionCookie) set(w http.ResponseWriter, token string) {
	c.write(w, token, int(account.SessionTime/time.Second))
}

func (c sessionCookie) remove(w http.ResponseWriter) { c.write(w, "", -1) }

func (c sessionCookie) write(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: c.name(), Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: c.secure, SameSite: http.SameSiteStrictMode,
	})
}

type sessionHandler struct {
	accounts AccountService
	cookie   sessionCookie
	logger   *slog.Logger
}

type signInRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type sessionResponse struct {
	User      userResponse `json:"user"`
	ExpiresAt time.Time    `json:"expires_at"`
}

// userResponse says what the user may do, so the rule about roles stays here.
type userResponse struct {
	Username   string       `json:"username"`
	Name       string       `json:"name"`
	Role       account.Role `json:"role"`
	CanApprove bool         `json:"can_approve"`
}

func (h sessionHandler) signIn(w http.ResponseWriter, r *http.Request) {
	var request signInRequest
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	if request.Username == "" || request.Password == "" || len(request.Username) > maxCredential || len(request.Password) > maxCredential {
		writeInvalidJSON(w, errors.New("username and password are required, with at most 200 bytes each"))
		return
	}
	token, session, err := h.accounts.SignIn(r.Context(), request.Username, request.Password)
	if err != nil {
		// The name is not logged: people sometimes type their password there.
		h.logger.WarnContext(r.Context(), "sign-in failed", "reason", err)
		writeError(r.Context(), w, h.logger, err)
		return
	}
	if old := h.cookie.read(r); old != "" {
		if err := h.accounts.SignOut(r.Context(), old); err != nil {
			h.logger.ErrorContext(r.Context(), "cannot end the old session", "error", err)
		}
	}
	h.logger.InfoContext(r.Context(), "signed in", "user_id", session.User.ID)
	h.cookie.set(w, token)
	w.Header().Set("Cache-Control", "no-store")
	writeSession(w, session)
}

// show tells the web application who is signed in after a page was loaded.
func (h sessionHandler) show(w http.ResponseWriter, r *http.Request) {
	writeSession(w, currentSession(r))
}

// signOut works without a session too, and may be repeated.
func (h sessionHandler) signOut(w http.ResponseWriter, r *http.Request) {
	if err := h.accounts.SignOut(r.Context(), h.cookie.read(r)); err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	h.cookie.remove(w)
	w.WriteHeader(http.StatusNoContent)
}

func writeSession(w http.ResponseWriter, session account.Session) {
	writeJSON(w, http.StatusOK, sessionResponse{
		User: userResponse{
			Username: session.User.Username, Name: session.User.Name, Role: session.User.Role, CanApprove: session.User.CanApprove(),
		},
		ExpiresAt: session.ExpiresAt,
	})
}
