//go:build integration

package integration_test

import (
	"net/http"
	"testing"
)

func TestHTTPCompleteOrderLifecycle(
	t *testing.T,
) {
	resetDatabase(t)

	created := createOrderThroughAPI(
		t,
		"HTTP-LIFECYCLE-1001",
	)

	if created.Status != "PLACED" {
		t.Fatalf(
			"created status = %s, want PLACED",
			created.Status,
		)
	}

	if created.Version != 1 {
		t.Fatalf(
			"created version = %d, want 1",
			created.Version,
		)
	}

	// Retrieve the newly created order.
	getResponse, getBody := sendJSONRequest(
		t,
		http.MethodGet,
		"/api/v1/orders/"+created.ID,
		nil,
	)

	requireStatus(
		t,
		getResponse,
		getBody,
		http.StatusOK,
	)

	var retrieved apiOrder

	decodeResponse(
		t,
		getBody,
		&retrieved,
	)

	if retrieved.ID != created.ID {
		t.Fatalf(
			"retrieved ID = %s, want %s",
			retrieved.ID,
			created.ID,
		)
	}

	// PLACED → ALLOCATED
	allocateResponse, allocateBody :=
		sendJSONRequest(
			t,
			http.MethodPatch,
			"/api/v1/orders/"+created.ID+"/status",
			map[string]any{
				"target_status": "allocated",
				"supplier_id":   "supplier-22",
				"actor_id":      "allocation-service",
				"reason":        "supplier selected",
			},
		)

	requireStatus(
		t,
		allocateResponse,
		allocateBody,
		http.StatusOK,
	)

	var allocated apiOrder

	decodeResponse(
		t,
		allocateBody,
		&allocated,
	)

	if allocated.Status != "ALLOCATED" {
		t.Fatalf(
			"allocated status = %s, want ALLOCATED",
			allocated.Status,
		)
	}

	if allocated.Version != 2 {
		t.Fatalf(
			"allocated version = %d, want 2",
			allocated.Version,
		)
	}

	if allocated.SupplierID != "supplier-22" {
		t.Fatalf(
			"supplier ID = %q, want supplier-22",
			allocated.SupplierID,
		)
	}

	// ALLOCATED → SHIPPED
	shipResponse, shipBody := sendJSONRequest(
		t,
		http.MethodPatch,
		"/api/v1/orders/"+created.ID+"/status",
		map[string]any{
			"target_status":   "SHIPPED",
			"carrier":         "UPS",
			"tracking_number": "1Z123456789",
			"actor_id":        "supplier-22",
			"reason":          "package handed to carrier",
		},
	)

	requireStatus(
		t,
		shipResponse,
		shipBody,
		http.StatusOK,
	)

	var shipped apiOrder

	decodeResponse(
		t,
		shipBody,
		&shipped,
	)

	if shipped.Status != "SHIPPED" {
		t.Fatalf(
			"shipped status = %s, want SHIPPED",
			shipped.Status,
		)
	}

	if shipped.Version != 3 {
		t.Fatalf(
			"shipped version = %d, want 3",
			shipped.Version,
		)
	}

	if shipped.TrackingNumber !=
		"1Z123456789" {
		t.Fatalf(
			"tracking number = %q",
			shipped.TrackingNumber,
		)
	}

	// SHIPPED → RETURNED
	returnResponse, returnBody :=
		sendJSONRequest(
			t,
			http.MethodPatch,
			"/api/v1/orders/"+created.ID+"/status",
			map[string]any{
				"target_status": "RETURNED",
				"return_reason": "item arrived damaged",
				"actor_id":      "customer-support",
				"reason":        "customer return approved",
			},
		)

	requireStatus(
		t,
		returnResponse,
		returnBody,
		http.StatusOK,
	)

	var returned apiOrder

	decodeResponse(
		t,
		returnBody,
		&returned,
	)

	if returned.Status != "RETURNED" {
		t.Fatalf(
			"returned status = %s, want RETURNED",
			returned.Status,
		)
	}

	if returned.Version != 4 {
		t.Fatalf(
			"returned version = %d, want 4",
			returned.Version,
		)
	}

	// Verify audit history.
	historyResponse, historyBody :=
		sendJSONRequest(
			t,
			http.MethodGet,
			"/api/v1/orders/"+created.ID+"/history",
			nil,
		)

	requireStatus(
		t,
		historyResponse,
		historyBody,
		http.StatusOK,
	)

	var history []apiHistoryEvent

	decodeResponse(
		t,
		historyBody,
		&history,
	)

	if len(history) != 4 {
		t.Fatalf(
			"history length = %d, want 4\nbody: %s",
			len(history),
			historyBody,
		)
	}

	expectedTransitions := []struct {
		from string
		to   string
	}{
		{
			from: "",
			to:   "PLACED",
		},
		{
			from: "PLACED",
			to:   "ALLOCATED",
		},
		{
			from: "ALLOCATED",
			to:   "SHIPPED",
		},
		{
			from: "SHIPPED",
			to:   "RETURNED",
		},
	}

	for index, expected := range expectedTransitions {
		event := history[index]

		if event.FromStatus != expected.from {
			t.Fatalf(
				"history[%d].from_status = %q, want %q",
				index,
				event.FromStatus,
				expected.from,
			)
		}

		if event.ToStatus != expected.to {
			t.Fatalf(
				"history[%d].to_status = %q, want %q",
				index,
				event.ToStatus,
				expected.to,
			)
		}
	}
}
func TestHTTPRejectsDuplicateOrder(
	t *testing.T,
) {
	resetDatabase(t)

	payload := map[string]any{
		"external_order_id": "HTTP-DUPLICATE-1001",
		"retailer_id":       "retailer-101",
		"actor_id":          "retailer-api",
		"items": []map[string]any{
			{
				"sku":              "SKU-100",
				"product_name":     "Keyboard",
				"quantity":         1,
				"unit_price_cents": 4999,
			},
		},
	}

	firstResponse, firstBody := sendJSONRequest(
		t,
		http.MethodPost,
		"/api/v1/orders",
		payload,
	)

	requireStatus(
		t,
		firstResponse,
		firstBody,
		http.StatusCreated,
	)

	secondResponse, secondBody := sendJSONRequest(
		t,
		http.MethodPost,
		"/api/v1/orders",
		payload,
	)

	requireStatus(
		t,
		secondResponse,
		secondBody,
		http.StatusConflict,
	)

	var errorEnvelope apiErrorEnvelope

	decodeResponse(
		t,
		secondBody,
		&errorEnvelope,
	)

	if errorEnvelope.Error.Code !=
		"DUPLICATE_ORDER" {
		t.Fatalf(
			"error code = %q, want DUPLICATE_ORDER",
			errorEnvelope.Error.Code,
		)
	}

	if errorEnvelope.Error.RequestID == "" {
		t.Fatal(
			"duplicate response is missing request_id",
		)
	}
}
func TestHTTPInvalidTransitionDoesNotMutateOrder(
	t *testing.T,
) {
	resetDatabase(t)

	created := createOrderThroughAPI(
		t,
		"HTTP-INVALID-TRANSITION-1001",
	)

	// Attempt PLACED → SHIPPED.
	response, body := sendJSONRequest(
		t,
		http.MethodPatch,
		"/api/v1/orders/"+created.ID+"/status",
		map[string]any{
			"target_status":   "SHIPPED",
			"carrier":         "UPS",
			"tracking_number": "1Z999",
			"actor_id":        "supplier-api",
		},
	)

	requireStatus(
		t,
		response,
		body,
		http.StatusConflict,
	)

	var errorEnvelope apiErrorEnvelope

	decodeResponse(
		t,
		body,
		&errorEnvelope,
	)

	if errorEnvelope.Error.Code !=
		"INVALID_STATE_TRANSITION" {
		t.Fatalf(
			"error code = %q, want INVALID_STATE_TRANSITION",
			errorEnvelope.Error.Code,
		)
	}

	// Retrieve the order and verify it was not changed.
	getResponse, getBody := sendJSONRequest(
		t,
		http.MethodGet,
		"/api/v1/orders/"+created.ID,
		nil,
	)

	requireStatus(
		t,
		getResponse,
		getBody,
		http.StatusOK,
	)

	var found apiOrder

	decodeResponse(
		t,
		getBody,
		&found,
	)

	if found.Status != "PLACED" {
		t.Fatalf(
			"status after rejected transition = %s, want PLACED",
			found.Status,
		)
	}

	if found.Version != 1 {
		t.Fatalf(
			"version after rejected transition = %d, want 1",
			found.Version,
		)
	}

	if found.Carrier != "" {
		t.Fatalf(
			"carrier was unexpectedly changed to %q",
			found.Carrier,
		)
	}

	if found.TrackingNumber != "" {
		t.Fatalf(
			"tracking number was unexpectedly changed to %q",
			found.TrackingNumber,
		)
	}

	// Only the original PLACED event should exist.
	historyResponse, historyBody :=
		sendJSONRequest(
			t,
			http.MethodGet,
			"/api/v1/orders/"+created.ID+"/history",
			nil,
		)

	requireStatus(
		t,
		historyResponse,
		historyBody,
		http.StatusOK,
	)

	var history []apiHistoryEvent

	decodeResponse(
		t,
		historyBody,
		&history,
	)

	if len(history) != 1 {
		t.Fatalf(
			"history length after rejected transition = %d, want 1",
			len(history),
		)
	}
}
func TestHealthEndpoints(
	t *testing.T,
) {
	liveResponse, liveBody := sendJSONRequest(
		t,
		http.MethodGet,
		"/health/live",
		nil,
	)

	requireStatus(
		t,
		liveResponse,
		liveBody,
		http.StatusOK,
	)

	if liveResponse.Header.Get(
		"X-Request-ID",
	) == "" {
		t.Fatal(
			"liveness response is missing X-Request-ID",
		)
	}

	readyResponse, readyBody := sendJSONRequest(
		t,
		http.MethodGet,
		"/health/ready",
		nil,
	)

	requireStatus(
		t,
		readyResponse,
		readyBody,
		http.StatusOK,
	)

	if readyResponse.Header.Get(
		"X-Request-ID",
	) == "" {
		t.Fatal(
			"readiness response is missing X-Request-ID",
		)
	}
}
