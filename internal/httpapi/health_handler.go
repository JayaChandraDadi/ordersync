package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

type databasePinger interface {
	Ping(ctx context.Context) error
}

// HealthHandler exposes liveness and readiness checks.
type HealthHandler struct {
	database databasePinger
	logger   *slog.Logger
}

func NewHealthHandler(
	database databasePinger,
	logger *slog.Logger,
) *HealthHandler {
	return &HealthHandler{
		database: database,
		logger:   logger,
	}
}

// Live confirms that the application process is running.
func (h *HealthHandler) Live(
	w http.ResponseWriter,
	r *http.Request,
) {
	_ = writeJSON(
		w,
		http.StatusOK,
		map[string]string{
			"service": "ordersync",
			"status":  "alive",
		},
	)
}

// Ready confirms that required dependencies are reachable.
func (h *HealthHandler) Ready(
	w http.ResponseWriter,
	r *http.Request,
) {
	ctx, cancel := context.WithTimeout(
		r.Context(),
		time.Second,
	)

	defer cancel()

	if err := h.database.Ping(ctx); err != nil {
		h.logger.Warn(
			"readiness check failed",
			"request_id",
			requestIDFromContext(r.Context()),
			"error",
			err,
		)

		_ = writeJSON(
			w,
			http.StatusServiceUnavailable,
			map[string]string{
				"service":  "ordersync",
				"status":   "not_ready",
				"database": "unreachable",
			},
		)

		return
	}

	_ = writeJSON(
		w,
		http.StatusOK,
		map[string]string{
			"service":  "ordersync",
			"status":   "ready",
			"database": "reachable",
		},
	)
}
