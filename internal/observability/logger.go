package observability

import (
	"log/slog"
	"os"
	"strings"
)

func NewLogger(level string) *slog.Logger {
	var l slog.Level
	if strings.EqualFold(level, "DEBUG") {
		l = slog.LevelDebug
	} else if strings.EqualFold(level, "WARN") {
		l = slog.LevelWarn
	} else if strings.EqualFold(level, "ERROR") {
		l = slog.LevelError
	} else {
		l = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: l}))
}
