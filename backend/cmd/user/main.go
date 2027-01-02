// Command user lets somebody use the application, or shuts them out.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/config"
	"smart-campaign-composer/internal/postgres"
	"smart-campaign-composer/internal/process"
)

var errUsage = errors.New("usage: user add username marketer|approver full name, or: user disable username")

func main() { process.Main(run) }

func run(ctx context.Context, logger *slog.Logger) error {
	if len(os.Args) < 3 {
		return errUsage
	}
	action, username, rest := os.Args[1], strings.ToLower(os.Args[2]), os.Args[3:]
	if strings.HasPrefix(username, account.DemoPrefix) {
		return fmt.Errorf("names with %q are only for the demo, see DEMO_USERS", account.DemoPrefix)
	}

	databaseURL, err := config.DatabaseURL(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	pool, err := postgres.Connect(ctx, databaseURL, 1)
	if err != nil {
		return fmt.Errorf("connect to postgres: %w", err)
	}
	defer pool.Close()
	users := postgres.NewUsers(pool)

	switch {
	case action == "add" && len(rest) >= 2:
		return add(ctx, users, account.User{Username: username, Role: account.Role(rest[0]), Name: strings.Join(rest[1:], " ")})
	case action == "disable" && len(rest) == 0:
		disabled, err := users.Disable(ctx, username)
		logger.Info("user disabled", "username", username, "was_active", disabled)
		return err
	default:
		return errUsage
	}
}

// add chooses the password itself: one that is typed stays in the history of
// the shell. Adding somebody again gives them a new one.
func add(ctx context.Context, users *postgres.Users, user account.User) error {
	password := rand.Text()
	hash, err := account.HashPassword(password)
	if err != nil {
		return err
	}
	if err := users.Save(ctx, user, hash); err != nil {
		return err
	}
	fmt.Printf("password of %s, shown only now: %s\n", user.Username, password)
	return nil
}
