package middleware

import (
	"log/slog"
	"net/http"

	"github.com/intamyuto/http-service/internal/contextex"
	"github.com/intamyuto/http-service/internal/logger"
	"github.com/intamyuto/http-service/internal/uuid"
)

func RequestId(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := uuid.NewV7().String()

		ctx := contextex.WithRequestId(r.Context(), requestID)
		ctx = logger.With(ctx, slog.String("request_id", requestID))

		w.Header().Set("X-Request-ID", requestID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
