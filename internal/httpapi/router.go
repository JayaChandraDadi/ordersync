package httpapi

import (
	"log/slog"
	"net/http"
)

// NewRouter configures routes and HTTP middleware.
func NewRouter(
	orderHandler *OrderHandler,
	healthHandler *HealthHandler,
	logger *slog.Logger,
) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc(
		"GET /{$}",
		func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			_ = writeJSON(
				w,
				http.StatusOK,
				map[string]string{
					"service": "ordersync",
					"status":  "running",
				},
			)
		},
	)

	mux.HandleFunc(
		"GET /health/live",
		healthHandler.Live,
	)

	mux.HandleFunc(
		"GET /health/ready",
		healthHandler.Ready,
	)

	mux.HandleFunc(
		"POST /api/v1/orders",
		orderHandler.Create,
	)

	mux.HandleFunc(
		"GET /api/v1/orders/{orderID}",
		orderHandler.GetByID,
	)

	mux.HandleFunc(
		"PATCH /api/v1/orders/{orderID}/status",
		orderHandler.TransitionStatus,
	)

	mux.HandleFunc(
		"GET /api/v1/orders/{orderID}/history",
		orderHandler.GetHistory,
	)

	return chain(
		mux,
		requestIDMiddleware,
		loggingMiddleware(logger),
		recoveryMiddleware(logger),
	)
}
