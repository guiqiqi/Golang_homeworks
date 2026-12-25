package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

type contextKey string

const requestIDKey contextKey = "request_id"

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (recorder *statusRecorder) WriteHeader(status int) {
	if recorder.wroteHeader {
		return
	}

	recorder.status = status
	recorder.wroteHeader = true
	recorder.ResponseWriter.WriteHeader(status)
}

func (recorder *statusRecorder) Write(body []byte) (int, error) {
	if !recorder.wroteHeader {
		recorder.WriteHeader(http.StatusOK)
	}

	return recorder.ResponseWriter.Write(body)
}

func requestLoggingMiddleware(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
			startedAt := time.Now()
			requestID := newRequestID()
			response.Header().Set("X-Request-ID", requestID)

			recorder := &statusRecorder{ResponseWriter: response}
			requestContext := context.WithValue(request.Context(), requestIDKey, requestID)
			next.ServeHTTP(recorder, request.WithContext(requestContext))

			status := recorder.status
			if status == 0 {
				status = http.StatusOK
			}

			logger.Info(
				"request completed",
				slog.String("method", request.Method),
				slog.String("path", request.URL.Path),
				slog.Int("status", status),
				slog.Duration("duration", time.Since(startedAt)),
				slog.String("request_id", requestID),
			)
		})
	}
}

func recoveryMiddleware(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.Error(
						"panic recovered",
						slog.String("method", request.Method),
						slog.String("path", request.URL.Path),
						slog.String("request_id", requestIDFromContext(request.Context())),
						slog.String("panic", fmt.Sprint(recovered)),
					)

					recorder, hasRecorder := response.(*statusRecorder)
					if !hasRecorder || !recorder.wroteHeader {
						writeJSON(response, http.StatusInternalServerError, ErrorResponse{
							Error: "internal server error",
							Code:  "INTERNAL_ERROR",
						})
					}
				}
			}()

			next.ServeHTTP(response, request)
		})
	}
}

func requestTimeoutMiddleware(timeout time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
			if timeout <= 0 {
				next.ServeHTTP(response, request)
				return
			}

			requestContext, cancel := context.WithTimeout(request.Context(), timeout)
			defer cancel()
			next.ServeHTTP(response, request.WithContext(requestContext))
		})
	}
}

func newRequestID() string {
	var randomBytes [16]byte
	if _, err := rand.Read(randomBytes[:]); err != nil {
		return hex.EncodeToString([]byte(time.Now().UTC().Format("20060102150405.000000000")))
	}

	return hex.EncodeToString(randomBytes[:])
}

func requestIDFromContext(ctx context.Context) string {
	requestID, _ := ctx.Value(requestIDKey).(string)
	return requestID
}
