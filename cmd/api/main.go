package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/JayaChandraDadi/ordersync/internal/config"
	"github.com/JayaChandraDadi/ordersync/internal/httpapi"
	"github.com/JayaChandraDadi/ordersync/internal/order"
	"github.com/JayaChandraDadi/ordersync/internal/platform/database"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(
			os.Stderr,
			"OrderSync stopped with an error: %v\n",
			err,
		)

		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf(
			"load configuration: %w",
			err,
		)
	}

	logger := slog.New(
		slog.NewJSONHandler(
			os.Stdout,
			nil,
		),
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
		return fmt.Errorf(
			"connect to PostgreSQL: %w",
			err,
		)
	}

	defer pool.Close()

	logger.Info(
		"PostgreSQL connection established",
	)

	repository := order.NewPostgresRepository(pool)
	service := order.NewService(repository)

	orderHandler := httpapi.NewOrderHandler(
		service,
		logger,
	)

	healthHandler := httpapi.NewHealthHandler(
		pool,
		logger,
	)

	router := httpapi.NewRouter(
		orderHandler,
		healthHandler,
		logger,
	)

	address := fmt.Sprintf(
		":%d",
		cfg.HTTPPort,
	)

	server := &http.Server{
		Addr:              address,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErrors := make(chan error, 1)

	go func() {
		logger.Info(
			"OrderSync server starting",
			"environment",
			cfg.AppEnv,
			"address",
			address,
		)

		serverErrors <- server.ListenAndServe()
	}()

	shutdownSignal, stopSignalNotifications :=
		signal.NotifyContext(
			context.Background(),
			os.Interrupt,
			syscall.SIGTERM,
		)

	defer stopSignalNotifications()

	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}

		return fmt.Errorf(
			"serve HTTP requests: %w",
			err,
		)

	case <-shutdownSignal.Done():
		logger.Info(
			"shutdown signal received",
		)
	}

	shutdownContext, cancelShutdown :=
		context.WithTimeout(
			context.Background(),
			10*time.Second,
		)

	defer cancelShutdown()

	if err := server.Shutdown(
		shutdownContext,
	); err != nil {
		_ = server.Close()

		return fmt.Errorf(
			"gracefully shut down HTTP server: %w",
			err,
		)
	}

	logger.Info(
		"OrderSync server stopped gracefully",
	)

	return nil
}
