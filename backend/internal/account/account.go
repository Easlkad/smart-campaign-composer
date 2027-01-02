// Package account knows who uses the application and what they may do.
package account

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

var (
	ErrNotSignedIn      = errors.New("sign in first")
	ErrWrongCredentials = errors.New("the username or the password is wrong")
	ErrBusy             = errors.New("too many people are signing in, try again in a moment")
	ErrInvalidUser      = errors.New("the username needs 3 to 50 letters, digits, dots, dashes or underscores, and the user a name and a known role")
)

// TooManyAttemptsError pauses the sign-in for one username.
type TooManyAttemptsError struct{ RetryIn time.Duration }

func (e *TooManyAttemptsError) Error() string { return "too many attempts, try again later" }

type Role string

const (
	// Marketer writes campaigns and may stop them.
	Marketer Role = "marketer"
	// Approver may also approve them.
	Approver Role = "approver"
)

// UserID is a type of its own, so that it is not confused with the ID of a campaign.
type UserID string

type User struct {
	ID       UserID
	Username string
	// Name is shown to other people.
	Name string
	Role Role
}

func (u User) CanApprove() bool { return u.Role == Approver }

var usernamePattern = regexp.MustCompile(`^[a-z0-9._-]{3,50}$`)

// Validate is for new users.
func (u User) Validate() error {
	knownRole := u.Role == Marketer || u.Role == Approver
	if !usernamePattern.MatchString(u.Username) || strings.TrimSpace(u.Name) == "" || !knownRole {
		return ErrInvalidUser
	}
	return nil
}

// Session is a user who is signed in.
type Session struct {
	User User
	// ExpiresAt moves ahead while the session is used.
	ExpiresAt time.Time
}
