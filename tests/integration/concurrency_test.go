//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/JayaChandraDadi/ordersync/internal/httpapi"
	"github.com/JayaChandraDadi/ordersync/internal/order"
)

func TestRepositoryConcurrentTransitions(
	t *testing.T,
) {
	resetDatabase(t)

	repository := order.NewPostgresRepository(
		testPool,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		15*time.Second,
	)

	defer cancel()

	created, err := repository.Create(
		ctx,
		order.CreateOrderParams{
			ExternalOrderID: "CONCURRENT-REPOSITORY-1001",
			RetailerID:      "retailer-101",
			ActorID:         "concurrency-test",
			Items: []order.OrderItem{
				{
					SKU:         "SKU-KEYBOARD",
					ProductName: "Wireless Keyboard",
					Quantity:    1,
					UnitPrice:   4999,
				},
			},
		},
	)

	if err != nil {
		t.Fatalf(
			"create test order: %v",
			err,
		)
	}

	const workerCount = 10

	start := make(chan struct{})

	results := make(
		chan error,
		workerCount,
	)

	var waitGroup sync.WaitGroup

	waitGroup.Add(workerCount)

	for worker := 0; worker < workerCount; worker++ {
		worker := worker

		go func() {
			defer waitGroup.Done()

			// Every goroutine waits here until the test releases
			// all workers at approximately the same time.
			<-start

			_, transitionErr := repository.Transition(
				ctx,
				order.TransitionOrderParams{
					OrderID:         created.ID,
					ExpectedVersion: 1,

					FromStatus: order.StatusPlaced,
					ToStatus:   order.StatusAllocated,

					SupplierID: "supplier-concurrent",

					ActorID: "worker",
					Reason:  "concurrent allocation attempt",
				},
			)

			if transitionErr != nil {
				results <- transitionErr
				return
			}

			results <- nil

			_ = worker
		}()
	}

	// Release every goroutine.
	close(start)

	waitGroup.Wait()
	close(results)

	successCount := 0
	conflictCount := 0

	for result := range results {
		switch {
		case result == nil:
			successCount++

		case errors.Is(
			result,
			order.ErrOrderVersionConflict,
		):
			conflictCount++

		default:
			t.Fatalf(
				"unexpected transition error: %v",
				result,
			)
		}
	}

	if successCount != 1 {
		t.Fatalf(
			"successful transitions = %d, want 1",
			successCount,
		)
	}

	if conflictCount != workerCount-1 {
		t.Fatalf(
			"version conflicts = %d, want %d",
			conflictCount,
			workerCount-1,
		)
	}

	found, err := repository.GetByID(
		ctx,
		created.ID,
	)

	if err != nil {
		t.Fatalf(
			"retrieve final order: %v",
			err,
		)
	}

	if found.Status != order.StatusAllocated {
		t.Fatalf(
			"final status = %s, want ALLOCATED",
			found.Status,
		)
	}

	if found.Version != 2 {
		t.Fatalf(
			"final version = %d, want 2",
			found.Version,
		)
	}

	history, err := repository.GetHistory(
		ctx,
		created.ID,
	)

	if err != nil {
		t.Fatalf(
			"retrieve final history: %v",
			err,
		)
	}

	// One event for order creation and one successful allocation.
	if len(history) != 2 {
		t.Fatalf(
			"history count = %d, want 2",
			len(history),
		)
	}

	if history[1].FromStatus != order.StatusPlaced {
		t.Fatalf(
			"transition from status = %s, want PLACED",
			history[1].FromStatus,
		)
	}

	if history[1].ToStatus != order.StatusAllocated {
		t.Fatalf(
			"transition to status = %s, want ALLOCATED",
			history[1].ToStatus,
		)
	}
}

type readBarrierRepository struct {
	inner order.Repository

	targetOrderID string
	arrivals      chan struct{}
	release       chan struct{}
}

func newReadBarrierRepository(
	inner order.Repository,
	targetOrderID string,
	expectedReaders int,
) *readBarrierRepository {
	return &readBarrierRepository{
		inner:         inner,
		targetOrderID: targetOrderID,
		arrivals: make(
			chan struct{},
			expectedReaders,
		),
		release: make(chan struct{}),
	}
}

func (r *readBarrierRepository) Create(
	ctx context.Context,
	params order.CreateOrderParams,
) (*order.Order, error) {
	return r.inner.Create(
		ctx,
		params,
	)
}

func (r *readBarrierRepository) GetByID(
	ctx context.Context,
	orderID string,
) (*order.Order, error) {
	found, err := r.inner.GetByID(
		ctx,
		orderID,
	)

	if err != nil {
		return nil, err
	}

	if orderID != r.targetOrderID {
		return found, nil
	}

	select {
	case r.arrivals <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	select {
	case <-r.release:
		return found, nil

	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (r *readBarrierRepository) Transition(
	ctx context.Context,
	params order.TransitionOrderParams,
) (*order.Order, error) {
	return r.inner.Transition(
		ctx,
		params,
	)
}

func (r *readBarrierRepository) GetHistory(
	ctx context.Context,
	orderID string,
) ([]order.StatusHistory, error) {
	return r.inner.GetHistory(
		ctx,
		orderID,
	)
}

type concurrentHTTPResult struct {
	statusCode int
	body       []byte
	err        error
}

func executeJSONRequest(
	client *http.Client,
	baseURL string,
	method string,
	path string,
	payload any,
) concurrentHTTPResult {
	encodedPayload, err := json.Marshal(
		payload,
	)

	if err != nil {
		return concurrentHTTPResult{
			err: err,
		}
	}

	request, err := http.NewRequest(
		method,
		baseURL+path,
		bytes.NewReader(encodedPayload),
	)

	if err != nil {
		return concurrentHTTPResult{
			err: err,
		}
	}

	request.Header.Set(
		"Content-Type",
		"application/json",
	)

	response, err := client.Do(request)

	if err != nil {
		return concurrentHTTPResult{
			err: err,
		}
	}

	defer response.Body.Close()

	body, err := io.ReadAll(
		response.Body,
	)

	if err != nil {
		return concurrentHTTPResult{
			err: err,
		}
	}

	return concurrentHTTPResult{
		statusCode: response.StatusCode,
		body:       body,
	}
}
func TestHTTPConcurrentTransitionsReturnVersionConflict(
	t *testing.T,
) {
	resetDatabase(t)

	created := createOrderThroughAPI(
		t,
		"CONCURRENT-HTTP-1001",
	)

	baseRepository := order.NewPostgresRepository(
		testPool,
	)

	barrierRepository := newReadBarrierRepository(
		baseRepository,
		created.ID,
		2,
	)

	logger := slog.New(
		slog.NewJSONHandler(
			io.Discard,
			nil,
		),
	)

	service := order.NewService(
		barrierRepository,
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

	concurrentServer := httptest.NewServer(
		router,
	)

	defer concurrentServer.Close()

	results := make(
		chan concurrentHTTPResult,
		2,
	)

	start := make(chan struct{})

	suppliers := []string{
		"supplier-A",
		"supplier-B",
	}

	for _, supplierID := range suppliers {
		supplierID := supplierID

		go func() {
			<-start

			result := executeJSONRequest(
				concurrentServer.Client(),
				concurrentServer.URL,
				http.MethodPatch,
				"/api/v1/orders/"+created.ID+"/status",
				map[string]any{
					"target_status": "ALLOCATED",
					"supplier_id":   supplierID,
					"actor_id":      supplierID,
					"reason":        "concurrent allocation",
				},
			)

			results <- result
		}()
	}

	close(start)

	// Wait until both requests have completed GetByID and therefore
	// both hold the same PLACED/version 1 view.
	for reader := 0; reader < 2; reader++ {
		select {
		case <-barrierRepository.arrivals:

		case <-time.After(5 * time.Second):
			t.Fatal(
				"timed out waiting for concurrent reads",
			)
		}
	}

	// Both requests may now attempt the database update.
	close(barrierRepository.release)

	successCount := 0
	conflictCount := 0

	for requestNumber := 0; requestNumber < 2; requestNumber++ {
		select {
		case result := <-results:
			if result.err != nil {
				t.Fatalf(
					"concurrent HTTP request failed: %v",
					result.err,
				)
			}

			switch result.statusCode {
			case http.StatusOK:
				successCount++

				var updated apiOrder

				decodeResponse(
					t,
					result.body,
					&updated,
				)

				if updated.Status != "ALLOCATED" {
					t.Fatalf(
						"successful status = %s, want ALLOCATED",
						updated.Status,
					)
				}

				if updated.Version != 2 {
					t.Fatalf(
						"successful version = %d, want 2",
						updated.Version,
					)
				}

			case http.StatusConflict:
				conflictCount++

				var errorEnvelope apiErrorEnvelope

				decodeResponse(
					t,
					result.body,
					&errorEnvelope,
				)

				if errorEnvelope.Error.Code !=
					"ORDER_VERSION_CONFLICT" {
					t.Fatalf(
						"conflict error code = %q, want ORDER_VERSION_CONFLICT\nbody: %s",
						errorEnvelope.Error.Code,
						result.body,
					)
				}

				if errorEnvelope.Error.RequestID == "" {
					t.Fatal(
						"conflict response has no request_id",
					)
				}

			default:
				t.Fatalf(
					"unexpected HTTP status = %d\nbody: %s",
					result.statusCode,
					result.body,
				)
			}

		case <-time.After(10 * time.Second):
			t.Fatal(
				"timed out waiting for concurrent HTTP response",
			)
		}
	}

	if successCount != 1 {
		t.Fatalf(
			"successful HTTP transitions = %d, want 1",
			successCount,
		)
	}

	if conflictCount != 1 {
		t.Fatalf(
			"HTTP version conflicts = %d, want 1",
			conflictCount,
		)
	}

	finalOrder, err := baseRepository.GetByID(
		context.Background(),
		created.ID,
	)

	if err != nil {
		t.Fatalf(
			"retrieve final order: %v",
			err,
		)
	}

	if finalOrder.Status != order.StatusAllocated {
		t.Fatalf(
			"final status = %s, want ALLOCATED",
			finalOrder.Status,
		)
	}

	if finalOrder.Version != 2 {
		t.Fatalf(
			"final version = %d, want 2",
			finalOrder.Version,
		)
	}

	history, err := baseRepository.GetHistory(
		context.Background(),
		created.ID,
	)

	if err != nil {
		t.Fatalf(
			"retrieve final history: %v",
			err,
		)
	}

	if len(history) != 2 {
		t.Fatalf(
			"history count = %d, want 2",
			len(history),
		)
	}
}
