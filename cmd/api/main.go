package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/JayaChandraDadi/ordersync/internal/config"
	"github.com/JayaChandraDadi/ordersync/internal/platform/database"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(
			os.Stderr,
			"failed to load configuration: %v\n",
			err,
		)

		os.Exit(1)
	}

	logger := slog.New(
		slog.NewJSONHandler(os.Stdout, nil),
	)

	databaseContext, cancelDatabaseContext :=
		context.WithTimeout(
			context.Background(),
			5*time.Second,
		)

	pool, err := database.NewPool(
		databaseContext,
		cfg.DatabaseURL,
	)

	cancelDatabaseContext()

	if err != nil {
		logger.Error(
			"failed to connect to PostgreSQL",
			"error",
			err,
		)

		os.Exit(1)
	}

	defer pool.Close()

	logger.Info(
		"PostgreSQL connection established",
	)

	mux := http.NewServeMux()

	mux.HandleFunc(
		"GET /",
		func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			w.Header().Set(
				"Content-Type",
				"application/json",
			)

			w.WriteHeader(http.StatusOK)

			_, err := w.Write(
				[]byte(
					`{"service":"ordersync","status":"running"}`,
				),
			)

			if err != nil {
				logger.Error(
					"failed to write response",
					"error",
					err,
				)
			}
		},
	)

	address := fmt.Sprintf(
		":%d",
		cfg.HTTPPort,
	)

	server := &http.Server{
		Addr:              address,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.Info(
		"OrderSync server starting",
		"environment",
		cfg.AppEnv,
		"address",
		address,
	)

	err = server.ListenAndServe()

	if err != nil &&
		err != http.ErrServerClosed {
		logger.Error(
			"OrderSync server stopped unexpectedly",
			"error",
			err,
		)

		os.Exit(1)
	}
}
