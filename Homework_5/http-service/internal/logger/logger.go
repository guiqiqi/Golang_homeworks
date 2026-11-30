package logger

import (
	"context"
	"log/slog"
	"os"

	"github.com/intamyuto/http-service/internal/contextex"
)

var defaultLogger = slog.New(
	slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}),
)

func With(ctx context.Context, args ...any) context.Context {
	current := logger(ctx)

	return contextex.WithLogger(ctx, current.With(args...))
}

func Info(ctx context.Context, msg string, args ...any) {
	current := logger(ctx)

	current.Info(msg, args...)
}

func Error(ctx context.Context, msg string, args ...any) {
	current := logger(ctx)

	current.Error(msg, args...)
}

func logger(ctx context.Context) *slog.Logger {
	current, ok := contextex.Logger(ctx)
	if !ok {
		return defaultLogger
	}

	return current
}
