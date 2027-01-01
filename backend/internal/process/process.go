// Package process holds the startup and exit behaviour shared by every command.
package process

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

// logLevel falls back to "info" for an empty or unknown name.
func logLevel(name string) slog.Level {
	var level slog.Level
	if err := level.UnmarshalText([]byte(name)); err != nil {
		return slog.LevelInfo
	}
	return level
}

// Main runs a command until it returns. The context is cancelled when the
// process is asked to stop, and an error ends the process with exit code 1.
func Main(run func(context.Context, *slog.Logger) error) {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel(os.Getenv("LOG_LEVEL"))}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	err := run(ctx, logger)
	stop()
	if err != nil {
		logger.Error("process failed", "error", err)
		os.Exit(1)
	}
}
