package httpapi

import (
	"time"

	"github.com/JayaChandraDadi/ordersync/internal/order"
)

type statusHistoryResponse struct {
	ID         int64          `json:"id"`
	OrderID    string         `json:"order_id"`
	FromStatus string         `json:"from_status,omitempty"`
	ToStatus   string         `json:"to_status"`
	ActorID    string         `json:"actor_id"`
	Reason     string         `json:"reason,omitempty"`
	Metadata   map[string]any `json:"metadata"`
	CreatedAt  time.Time      `json:"created_at"`
}

func newStatusHistoryResponse(
	history []order.StatusHistory,
) []statusHistoryResponse {
	response := make(
		[]statusHistoryResponse,
		len(history),
	)

	for index, event := range history {
		response[index] = statusHistoryResponse{
			ID:         event.ID,
			OrderID:    event.OrderID,
			FromStatus: event.FromStatus.String(),
			ToStatus:   event.ToStatus.String(),
			ActorID:    event.ActorID,
			Reason:     event.Reason,
			Metadata:   event.Metadata,
			CreatedAt:  event.CreatedAt,
		}
	}

	return response
}

type createOrderRequest struct {
	ExternalOrderID string                   `json:"external_order_id"`
	RetailerID      string                   `json:"retailer_id"`
	ActorID         string                   `json:"actor_id"`
	Items           []createOrderItemRequest `json:"items"`
}

type createOrderItemRequest struct {
	SKU            string `json:"sku"`
	ProductName    string `json:"product_name"`
	Quantity       int    `json:"quantity"`
	UnitPriceCents int64  `json:"unit_price_cents"`
}

type orderResponse struct {
	ID              string              `json:"id"`
	ExternalOrderID string              `json:"external_order_id"`
	RetailerID      string              `json:"retailer_id"`
	SupplierID      string              `json:"supplier_id,omitempty"`
	Status          string              `json:"status"`
	Carrier         string              `json:"carrier,omitempty"`
	TrackingNumber  string              `json:"tracking_number,omitempty"`
	ReturnReason    string              `json:"return_reason,omitempty"`
	Version         int64               `json:"version"`
	Items           []orderItemResponse `json:"items"`
	CreatedAt       time.Time           `json:"created_at"`
	UpdatedAt       time.Time           `json:"updated_at"`
}
type transitionOrderRequest struct {
	TargetStatus   string `json:"target_status"`
	SupplierID     string `json:"supplier_id"`
	Carrier        string `json:"carrier"`
	TrackingNumber string `json:"tracking_number"`
	ReturnReason   string `json:"return_reason"`
	ActorID        string `json:"actor_id"`
	Reason         string `json:"reason"`
}
type orderItemResponse struct {
	ID             string `json:"id"`
	SKU            string `json:"sku"`
	ProductName    string `json:"product_name"`
	Quantity       int    `json:"quantity"`
	UnitPriceCents int64  `json:"unit_price_cents"`
}

type errorResponse struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Field     string `json:"field,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

func newOrderResponse(
	currentOrder *order.Order,
) orderResponse {
	items := make(
		[]orderItemResponse,
		len(currentOrder.Items),
	)

	for index, item := range currentOrder.Items {
		items[index] = orderItemResponse{
			ID:             item.ID,
			SKU:            item.SKU,
			ProductName:    item.ProductName,
			Quantity:       item.Quantity,
			UnitPriceCents: item.UnitPrice,
		}
	}

	return orderResponse{
		ID:              currentOrder.ID,
		ExternalOrderID: currentOrder.ExternalOrderID,
		RetailerID:      currentOrder.RetailerID,
		SupplierID:      currentOrder.SupplierID,
		Status:          currentOrder.Status.String(),
		Carrier:         currentOrder.Carrier,
		TrackingNumber:  currentOrder.TrackingNumber,
		ReturnReason:    currentOrder.ReturnReason,
		Version:         currentOrder.Version,
		Items:           items,
		CreatedAt:       currentOrder.CreatedAt,
		UpdatedAt:       currentOrder.UpdatedAt,
	}
}
