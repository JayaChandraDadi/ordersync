package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"
)

type contextKey string

const requestIDContextKey contextKey = "request_id"

type middleware func(http.Handler) http.Handler

func chain(
	handler http.Handler,
	middlewares ...middleware,
) http.Handler {
	for index := len(middlewares) - 1; index >= 0; index-- {
		handler = middlewares[index](handler)
	}

	return handler
}

func requestIDMiddleware(
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(
		func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			requestID := newRequestID()

			ctx := context.WithValue(
				r.Context(),
				requestIDContextKey,
				requestID,
			)

			w.Header().Set(
				"X-Request-ID",
				requestID,
			)

			next.ServeHTTP(
				w,
				r.WithContext(ctx),
			)
		},
	)
}

func requestIDFromContext(
	ctx context.Context,
) string {
	requestID, ok := ctx.Value(
		requestIDContextKey,
	).(string)

	if !ok {
		return ""
	}

	return requestID
}

func newRequestID() string {
	randomBytes := make([]byte, 16)

	if _, err := rand.Read(randomBytes); err == nil {
		return "req-" + hex.EncodeToString(
			randomBytes,
		)
	}

	return fmt.Sprintf(
		"req-%d",
		time.Now().UnixNano(),
	)
}

type responseRecorder struct {
	http.ResponseWriter
	statusCode int
	bytes      int
}

func (r *responseRecorder) WriteHeader(
	statusCode int,
) {
	if r.statusCode != 0 {
		return
	}

	r.statusCode = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}

func (r *responseRecorder) Write(
	data []byte,
) (int, error) {
	if r.statusCode == 0 {
		r.WriteHeader(http.StatusOK)
	}

	written, err := r.ResponseWriter.Write(data)
	r.bytes += written

	return written, err
}

// Unwrap allows net/http response controllers to access
// the original ResponseWriter.
func (r *responseRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func loggingMiddleware(
	logger *slog.Logger,
) middleware {
	return func(
		next http.Handler,
	) http.Handler {
		return http.HandlerFunc(
			func(
				w http.ResponseWriter,
				r *http.Request,
			) {
				startedAt := time.Now()

				recorder := &responseRecorder{
					ResponseWriter: w,
				}

				next.ServeHTTP(
					recorder,
					r,
				)

				statusCode := recorder.statusCode

				if statusCode == 0 {
					statusCode = http.StatusOK
				}

				attributes := []any{
					"request_id",
					requestIDFromContext(r.Context()),
					"method",
					r.Method,
					"path",
					r.URL.Path,
					"status",
					statusCode,
					"response_bytes",
					recorder.bytes,
					"duration_ms",
					time.Since(startedAt).Milliseconds(),
				}

				switch {
				case statusCode >= 500:
					logger.Error(
						"http request completed",
						attributes...,
					)

				case statusCode >= 400:
					logger.Warn(
						"http request completed",
						attributes...,
					)

				default:
					logger.Info(
						"http request completed",
						attributes...,
					)
				}
			},
		)
	}
}

func recoveryMiddleware(
	logger *slog.Logger,
) middleware {
	return func(
		next http.Handler,
	) http.Handler {
		return http.HandlerFunc(
			func(
				w http.ResponseWriter,
				r *http.Request,
			) {
				defer func() {
					recovered := recover()

					if recovered == nil {
						return
					}

					logger.Error(
						"panic recovered from HTTP request",
						"request_id",
						requestIDFromContext(r.Context()),
						"method",
						r.Method,
						"path",
						r.URL.Path,
						"panic",
						recovered,
						"stack",
						string(debug.Stack()),
					)

					writeAPIError(
						w,
						r,
						http.StatusInternalServerError,
						"INTERNAL_SERVER_ERROR",
						"an unexpected error occurred",
						"",
					)
				}()

				next.ServeHTTP(w, r)
			},
		)
	}
}
