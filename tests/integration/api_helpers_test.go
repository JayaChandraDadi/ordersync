//go:build integration

package integration_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"
)

type apiOrder struct {
	ID              string         `json:"id"`
	ExternalOrderID string         `json:"external_order_id"`
	RetailerID      string         `json:"retailer_id"`
	SupplierID      string         `json:"supplier_id"`
	Status          string         `json:"status"`
	Carrier         string         `json:"carrier"`
	TrackingNumber  string         `json:"tracking_number"`
	ReturnReason    string         `json:"return_reason"`
	Version         int64          `json:"version"`
	Items           []apiOrderItem `json:"items"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

type apiOrderItem struct {
	ID             string `json:"id"`
	SKU            string `json:"sku"`
	ProductName    string `json:"product_name"`
	Quantity       int    `json:"quantity"`
	UnitPriceCents int64  `json:"unit_price_cents"`
}

type apiHistoryEvent struct {
	ID         int64          `json:"id"`
	OrderID    string         `json:"order_id"`
	FromStatus string         `json:"from_status"`
	ToStatus   string         `json:"to_status"`
	ActorID    string         `json:"actor_id"`
	Reason     string         `json:"reason"`
	Metadata   map[string]any `json:"metadata"`
	CreatedAt  time.Time      `json:"created_at"`
}

type apiErrorEnvelope struct {
	Error struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		Field     string `json:"field"`
		RequestID string `json:"request_id"`
	} `json:"error"`
}

func sendJSONRequest(
	t *testing.T,
	method string,
	path string,
	payload any,
) (*http.Response, []byte) {
	t.Helper()

	var body io.Reader

	if payload != nil {
		encodedPayload, err := json.Marshal(
			payload,
		)

		if err != nil {
			t.Fatalf(
				"marshal request payload: %v",
				err,
			)
		}

		body = bytes.NewReader(
			encodedPayload,
		)
	}

	request, err := http.NewRequest(
		method,
		testServer.URL+path,
		body,
	)

	if err != nil {
		t.Fatalf(
			"create HTTP request: %v",
			err,
		)
	}

	if payload != nil {
		request.Header.Set(
			"Content-Type",
			"application/json",
		)
	}

	response, err := testServer.Client().Do(
		request,
	)

	if err != nil {
		t.Fatalf(
			"execute HTTP request: %v",
			err,
		)
	}

	defer response.Body.Close()

	responseBody, err := io.ReadAll(
		response.Body,
	)

	if err != nil {
		t.Fatalf(
			"read HTTP response: %v",
			err,
		)
	}

	return response, responseBody
}

func decodeResponse(
	t *testing.T,
	body []byte,
	destination any,
) {
	t.Helper()

	if err := json.Unmarshal(
		body,
		destination,
	); err != nil {
		t.Fatalf(
			"decode response body: %v\nbody: %s",
			err,
			body,
		)
	}
}

func requireStatus(
	t *testing.T,
	response *http.Response,
	body []byte,
	expectedStatus int,
) {
	t.Helper()

	if response.StatusCode != expectedStatus {
		t.Fatalf(
			"HTTP status = %d, want %d\nbody: %s",
			response.StatusCode,
			expectedStatus,
			body,
		)
	}
}

func createOrderThroughAPI(
	t *testing.T,
	externalOrderID string,
) apiOrder {
	t.Helper()

	response, body := sendJSONRequest(
		t,
		http.MethodPost,
		"/api/v1/orders",
		map[string]any{
			"external_order_id": externalOrderID,
			"retailer_id":       "integration-retailer",
			"actor_id":          "integration-test",
			"items": []map[string]any{
				{
					"sku":              "SKU-KEYBOARD",
					"product_name":     "Wireless Keyboard",
					"quantity":         2,
					"unit_price_cents": 4999,
				},
			},
		},
	)

	requireStatus(
		t,
		response,
		body,
		http.StatusCreated,
	)

	var created apiOrder

	decodeResponse(
		t,
		body,
		&created,
	)

	if created.ID == "" {
		t.Fatal(
			"created order has an empty ID",
		)
	}

	return created
}
