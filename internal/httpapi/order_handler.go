package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/JayaChandraDadi/ordersync/internal/order"
)

// OrderService describes the application operations
// required by the HTTP handler.
type OrderService interface {
	Create(
		ctx context.Context,
		params order.CreateOrderParams,
	) (*order.Order, error)

	GetByID(
		ctx context.Context,
		orderID string,
	) (*order.Order, error)
	TransitionStatus(
		ctx context.Context,
		orderID string,
		request order.TransitionRequest,
	) (*order.Order, error)
	GetHistory(
		ctx context.Context,
		orderID string,
	) ([]order.StatusHistory, error)
}

// OrderHandler handles HTTP order requests.
type OrderHandler struct {
	service OrderService
	logger  *slog.Logger
}

// NewOrderHandler creates an order HTTP handler.
func NewOrderHandler(
	service OrderService,
	logger *slog.Logger,
) *OrderHandler {
	return &OrderHandler{
		service: service,
		logger:  logger,
	}
}

// Create handles POST /api/v1/orders.
func (h *OrderHandler) Create(
	w http.ResponseWriter,
	r *http.Request,
) {
	var request createOrderRequest

	if err := decodeJSON(
		w,
		r,
		&request,
	); err != nil {
		writeAPIError(
			w,
			r,
			http.StatusBadRequest,
			"INVALID_JSON",
			err.Error(),
			"",
		)

		return
	}

	items := make(
		[]order.OrderItem,
		len(request.Items),
	)

	for index, item := range request.Items {
		items[index] = order.OrderItem{
			SKU:         item.SKU,
			ProductName: item.ProductName,
			Quantity:    item.Quantity,
			UnitPrice:   item.UnitPriceCents,
		}
	}

	created, err := h.service.Create(
		r.Context(),
		order.CreateOrderParams{
			ExternalOrderID: request.ExternalOrderID,
			RetailerID:      request.RetailerID,
			ActorID:         request.ActorID,
			Items:           items,
		},
	)

	if err != nil {
		h.handleServiceError(
			w,
			r,
			err,
		)

		return
	}

	w.Header().Set(
		"Location",
		fmt.Sprintf(
			"/api/v1/orders/%s",
			created.ID,
		),
	)

	if err := writeJSON(
		w,
		http.StatusCreated,
		newOrderResponse(created),
	); err != nil {
		h.logger.Error(
			"failed to write create-order response",
			"error",
			err,
			"order_id",
			created.ID,
		)
	}
}

// GetByID handles GET /api/v1/orders/{orderID}.
func (h *OrderHandler) GetByID(
	w http.ResponseWriter,
	r *http.Request,
) {
	orderID := r.PathValue("orderID")

	found, err := h.service.GetByID(
		r.Context(),
		orderID,
	)

	if err != nil {
		h.handleServiceError(
			w,
			r,
			err,
		)

		return
	}

	if err := writeJSON(
		w,
		http.StatusOK,
		newOrderResponse(found),
	); err != nil {
		h.logger.Error(
			"failed to write get-order response",
			"error",
			err,
			"order_id",
			found.ID,
		)
	}
}

func (h *OrderHandler) handleServiceError(
	w http.ResponseWriter,
	r *http.Request,
	err error,
) {
	var validationError order.ValidationError
	var invalidStatusError order.InvalidStatusError
	var missingFieldError order.MissingFieldError
	var transitionError order.InvalidTransitionError

	switch {
	case errors.As(
		err,
		&validationError,
	):
		writeAPIError(
			w,
			r,
			http.StatusBadRequest,
			"VALIDATION_ERROR",
			validationError.Message,
			validationError.Field,
		)

	case errors.Is(
		err,
		order.ErrOrderNotFound,
	):
		writeAPIError(
			w,
			r,
			http.StatusNotFound,
			"ORDER_NOT_FOUND",
			"order was not found",
			"",
		)

	case errors.Is(
		err,
		order.ErrDuplicateOrder,
	):
		writeAPIError(
			w,
			r,
			http.StatusConflict,
			"DUPLICATE_ORDER",
			order.ErrDuplicateOrder.Error(),
			"external_order_id",
		)

	case errors.As(
		err,
		&missingFieldError,
	):
		writeAPIError(
			w,
			r,
			http.StatusBadRequest,
			"MISSING_TRANSITION_FIELD",
			missingFieldError.Error(),
			missingFieldError.Field,
		)

	case errors.As(
		err,
		&invalidStatusError,
	):
		writeAPIError(
			w,
			r,
			http.StatusBadRequest,
			"INVALID_STATUS",
			invalidStatusError.Error(),
			"status",
		)

	case errors.As(
		err,
		&transitionError,
	):
		writeAPIError(
			w,
			r,
			http.StatusConflict,
			"INVALID_STATE_TRANSITION",
			transitionError.Error(),
			"target_status",
		)
	case errors.Is(
		err,
		order.ErrOrderVersionConflict,
	):
		writeAPIError(
			w,
			r,
			http.StatusConflict,
			"ORDER_VERSION_CONFLICT",
			order.ErrOrderVersionConflict.Error(),
			"",
		)
	default:
		h.logger.Error(
			"order request failed",
			"method",
			r.Method,
			"path",
			r.URL.Path,
			"error",
			err,
		)

		writeAPIError(
			w,
			r,
			http.StatusInternalServerError,
			"INTERNAL_SERVER_ERROR",
			"an unexpected error occurred",
			"",
		)
	}
}

// TransitionStatus handles PATCH /api/v1/orders/{orderID}/status.
func (h *OrderHandler) TransitionStatus(
	w http.ResponseWriter,
	r *http.Request,
) {
	orderID := r.PathValue("orderID")

	var request transitionOrderRequest

	if err := decodeJSON(
		w,
		r,
		&request,
	); err != nil {
		writeAPIError(
			w,
			r,
			http.StatusBadRequest,
			"INVALID_JSON",
			err.Error(),
			"",
		)

		return
	}

	updated, err := h.service.TransitionStatus(
		r.Context(),
		orderID,
		order.TransitionRequest{
			TargetStatus: order.Status(
				request.TargetStatus,
			),
			SupplierID:     request.SupplierID,
			Carrier:        request.Carrier,
			TrackingNumber: request.TrackingNumber,
			ReturnReason:   request.ReturnReason,
			ActorID:        request.ActorID,
			Reason:         request.Reason,
		},
	)

	if err != nil {
		h.handleServiceError(
			w,
			r,
			err,
		)

		return
	}

	if err := writeJSON(
		w,
		http.StatusOK,
		newOrderResponse(updated),
	); err != nil {
		h.logger.Error(
			"order request failed",
			"request_id",
			requestIDFromContext(r.Context()),
			"method",
			r.Method,
			"path",
			r.URL.Path,
			"error",
			err,
		)
	}
}

// GetHistory handles GET /api/v1/orders/{orderID}/history.
func (h *OrderHandler) GetHistory(
	w http.ResponseWriter,
	r *http.Request,
) {
	orderID := r.PathValue("orderID")

	history, err := h.service.GetHistory(
		r.Context(),
		orderID,
	)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}

	if err := writeJSON(
		w,
		http.StatusOK,
		newStatusHistoryResponse(history),
	); err != nil {
		h.logger.Error(
			"failed to write order-history response",
			"request_id",
			requestIDFromContext(r.Context()),
			"order_id",
			orderID,
			"error",
			err,
		)
	}
}
