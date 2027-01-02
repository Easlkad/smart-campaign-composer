package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/account"
)

// extendAfter saves a write for most requests. Sessions may end this much early.
const extendAfter = time.Minute

// Users implements account.Store.
type Users struct{ pool *pgxpool.Pool }

func NewUsers(pool *pgxpool.Pool) *Users { return &Users{pool: pool} }

// Save creates a user, or replaces everything about one with the same name. All
// sessions of that user end.
func (u *Users) Save(ctx context.Context, user account.User, passwordHash string) error {
	if err := user.Validate(); err != nil {
		return err
	}
	const save = `
		INSERT INTO users (username, name, role, password_hash) VALUES ($1, $2, $3, $4)
		ON CONFLICT (username) DO UPDATE
		SET name = excluded.name, role = excluded.role, password_hash = excluded.password_hash, disabled_at = NULL`
	err := pgx.BeginFunc(ctx, u.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, save, user.Username, user.Name, user.Role, passwordHash); err != nil {
			return err
		}
		return endSessionsOf(ctx, tx, user.Username)
	})
	if err != nil {
		return fmt.Errorf("save user: %w", err)
	}
	return nil
}

// Disable signs a user out and does not let them in again. It returns false
// when there is no such active user.
func (u *Users) Disable(ctx context.Context, username string) (bool, error) {
	disabled := false
	err := pgx.BeginFunc(ctx, u.pool, func(tx pgx.Tx) error {
		changed, err := tx.Exec(ctx, `UPDATE users SET disabled_at = now() WHERE username = $1 AND disabled_at IS NULL`, username)
		if err != nil {
			return err
		}
		disabled = changed.RowsAffected() > 0
		return endSessionsOf(ctx, tx, username)
	})
	if err != nil {
		return false, fmt.Errorf("disable user: %w", err)
	}
	return disabled, nil
}

func endSessionsOf(ctx context.Context, tx pgx.Tx, username string) error {
	_, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = (SELECT id FROM users WHERE username = $1)`, username)
	return err
}

func (u *Users) FindPassword(ctx context.Context, username string) (account.UserID, string, error) {
	const query = `SELECT id::text, password_hash FROM users WHERE username = $1 AND disabled_at IS NULL`
	var id account.UserID
	var hash string
	err := u.pool.QueryRow(ctx, query, username).Scan(&id, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", account.ErrNoUser
	}
	if err != nil {
		return "", "", fmt.Errorf("find user: %w", err)
	}
	return id, hash, nil
}

// CountAttempt also removes old attempts: anybody can invent usernames.
func (u *Users) CountAttempt(ctx context.Context, username string, window time.Duration) (int, time.Duration, error) {
	// now() is when a statement began, which may be before the first of several
	// attempts at once. So the time that is left is limited as well.
	const count = `
		INSERT INTO sign_in_attempts AS known (username_hash, attempts, started_at) VALUES ($1, 1, now())
		ON CONFLICT (username_hash) DO UPDATE SET
			attempts = CASE WHEN known.started_at <= now() - $2::interval THEN 1 ELSE known.attempts + 1 END,
			started_at = CASE WHEN known.started_at <= now() - $2::interval THEN now() ELSE known.started_at END
		RETURNING attempts, least($2::interval, started_at + $2::interval - now())`

	hash := sha256.Sum256([]byte(username))
	if _, err := u.pool.Exec(ctx, `DELETE FROM sign_in_attempts WHERE started_at <= now() - $1::interval`, window); err != nil {
		return 0, 0, fmt.Errorf("remove old attempts: %w", err)
	}
	var attempts int
	var left time.Duration
	if err := u.pool.QueryRow(ctx, count, hash[:], window).Scan(&attempts, &left); err != nil {
		return 0, 0, fmt.Errorf("count attempt: %w", err)
	}
	return attempts, left, nil
}

func (u *Users) ForgetAttempts(ctx context.Context, username string) error {
	hash := sha256.Sum256([]byte(username))
	if _, err := u.pool.Exec(ctx, `DELETE FROM sign_in_attempts WHERE username_hash = $1`, hash[:]); err != nil {
		return fmt.Errorf("forget attempts: %w", err)
	}
	return nil
}

func (u *Users) StartSession(ctx context.Context, tokenHash []byte, user account.UserID, lifetime, idle time.Duration) (account.Session, error) {
	const removeOld = `DELETE FROM sessions WHERE expires_at <= now() OR last_used_at <= now() - $1::interval`
	if _, err := u.pool.Exec(ctx, removeOld, idle); err != nil {
		return account.Session{}, fmt.Errorf("remove old sessions: %w", err)
	}
	const start = `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, now() + $3::interval)`
	if _, err := u.pool.Exec(ctx, start, tokenHash, user, lifetime); err != nil {
		return account.Session{}, fmt.Errorf("start session: %w", err)
	}
	// Reading it back also refuses a user who was disabled just now.
	return u.UseSession(ctx, tokenHash, idle, false)
}

func (u *Users) UseSession(ctx context.Context, tokenHash []byte, idle time.Duration, extend bool) (account.Session, error) {
	const query = `
		SELECT users.id::text, username, name, role, least(expires_at, last_used_at + $2::interval), last_used_at <= now() - $3::interval
		FROM sessions JOIN users ON users.id = user_id
		WHERE token_hash = $1 AND disabled_at IS NULL AND expires_at > now() AND last_used_at > now() - $2::interval`

	var session account.Session
	var worthExtending bool
	err := u.pool.QueryRow(ctx, query, tokenHash, idle, extendAfter).Scan(
		&session.User.ID, &session.User.Username, &session.User.Name, &session.User.Role, &session.ExpiresAt, &worthExtending)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.Session{}, account.ErrNotSignedIn
	}
	if err != nil {
		return account.Session{}, fmt.Errorf("find session: %w", err)
	}
	if !extend || !worthExtending {
		return session, nil
	}
	const extendSession = `
		UPDATE sessions SET last_used_at = now() WHERE token_hash = $1
		RETURNING least(expires_at, last_used_at + $2::interval)`
	err = u.pool.QueryRow(ctx, extendSession, tokenHash, idle).Scan(&session.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.Session{}, account.ErrNotSignedIn // Signed out just now.
	}
	if err != nil {
		return account.Session{}, fmt.Errorf("extend session: %w", err)
	}
	return session, nil
}

func (u *Users) EndSession(ctx context.Context, tokenHash []byte) error {
	if _, err := u.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash); err != nil {
		return fmt.Errorf("end session: %w", err)
	}
	return nil
}

// PrepareDemo makes sure that the demo users exist only where they are wanted.
// It leaves a demo user alone who is right already, and so stays signed in.
func (u *Users) PrepareDemo(ctx context.Context, wanted bool) error {
	for _, demo := range account.DemoUsers {
		if !wanted {
			if _, err := u.Disable(ctx, demo.Username); err != nil {
				return err
			}
			continue
		}
		if _, hash, err := u.FindPassword(ctx, demo.Username); err == nil {
			if right, err := account.CheckPassword(hash, demo.Password); err == nil && right {
				continue
			}
		}
		hash, err := account.HashPassword(demo.Password)
		if err != nil {
			return err
		}
		if err := u.Save(ctx, demo.User, hash); err != nil {
			return err
		}
	}
	return nil
}
