package logger

import (
	"fmt"
	"log/slog"
	"os"
)

// Setup logs JSON to stdout. An unknown level fails the start instead of
// logging at one nobody asked for.
func Setup(level string) error {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(level)); err != nil {
		return fmt.Errorf("log.level: %w", err)
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl})))
	return nil
}
