//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/JayaChandraDadi/ordersync/internal/httpapi"
	"github.com/JayaChandraDadi/ordersync/internal/order"
	"github.com/JayaChandraDadi/ordersync/internal/platform/database"
	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultTestDatabaseURL = "postgres://ordersync:ordersync@localhost:5433/ordersync_test?sslmode=disable"

var (
	testPool   *pgxpool.Pool
	testServer *httptest.Server
)

func TestMain(m *testing.M) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		databaseURL = defaultTestDatabaseURL
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)

	pool, err := database.NewPool(
		ctx,
		databaseURL,
	)

	cancel()

	if err != nil {
		fmt.Fprintf(
			os.Stderr,
			"connect to integration-test database: %v\n",
			err,
		)

		os.Exit(1)
	}

	testPool = pool

	schemaContext, cancelSchemaContext :=
		context.WithTimeout(
			context.Background(),
			5*time.Second,
		)

	err = verifyTestSchema(
		schemaContext,
		testPool,
	)

	cancelSchemaContext()

	if err != nil {
		testPool.Close()

		fmt.Fprintf(
			os.Stderr,
			"integration-test schema is unavailable: %v\n"+
				"run `make test-db-reset` first\n",
			err,
		)

		os.Exit(1)
	}

	// Discard application logs during integration tests.
	// Failed tests will still print response bodies and errors.
	logger := slog.New(
		slog.NewJSONHandler(
			io.Discard,
			nil,
		),
	)

	repository := order.NewPostgresRepository(
		testPool,
	)

	service := order.NewService(
		repository,
	)

	orderHandler := httpapi.NewOrderHandler(
		service,
		logger,
	)

	healthHandler := httpapi.NewHealthHandler(
		testPool,
		logger,
	)

	router := httpapi.NewRouter(
		orderHandler,
		healthHandler,
		logger,
	)

	testServer = httptest.NewServer(
		router,
	)

	exitCode := m.Run()

	testServer.Close()
	testPool.Close()

	os.Exit(exitCode)
}

func verifyTestSchema(
	ctx context.Context,
	pool *pgxpool.Pool,
) error {
	const query = `
		SELECT
			to_regclass('public.orders') IS NOT NULL,
			to_regclass('public.order_items') IS NOT NULL,
			to_regclass('public.order_status_history') IS NOT NULL
	`

	var ordersExists bool
	var itemsExists bool
	var historyExists bool

	err := pool.QueryRow(
		ctx,
		query,
	).Scan(
		&ordersExists,
		&itemsExists,
		&historyExists,
	)

	if err != nil {
		return fmt.Errorf(
			"query schema: %w",
			err,
		)
	}

	if !ordersExists ||
		!itemsExists ||
		!historyExists {
		return fmt.Errorf(
			"required OrderSync tables do not exist",
		)
	}

	return nil
}

func resetDatabase(
	t *testing.T,
) {
	t.Helper()

	const query = `
		TRUNCATE TABLE
			order_status_history,
			order_items,
			orders
		RESTART IDENTITY CASCADE
	`

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	defer cancel()

	_, err := testPool.Exec(
		ctx,
		query,
	)

	if err != nil {
		t.Fatalf(
			"reset integration-test database: %v",
			err,
		)
	}
}
