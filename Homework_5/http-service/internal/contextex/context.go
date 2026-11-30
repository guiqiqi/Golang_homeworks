package contextex

import (
	"context"
	"log/slog"
)

type ctxRequestId struct{}

func WithRequestId(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxRequestId{}, id)
}

func RequestId(ctx context.Context) string {
	id, ok := ctx.Value(ctxRequestId{}).(string)
	if !ok {
		return ""
	}

	return id
}

type ctxLoggerId struct{}

func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, ctxLoggerId{}, logger)
}

func Logger(ctx context.Context) (*slog.Logger, bool) {
	logger, ok := ctx.Value(ctxLoggerId{}).(*slog.Logger)
	if !ok {
		return nil, false
	}

	return logger, ok
}
