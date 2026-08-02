package order

import (
	"context"
	"fmt"
	"strings"
)

// Service coordinates order business operations.
type Service struct {
	repository Repository
}

// NewService creates an order service.
func NewService(repository Repository) *Service {
	return &Service{
		repository: repository,
	}
}

// Create validates and creates a new order.
func (s *Service) Create(
	ctx context.Context,
	params CreateOrderParams,
) (*Order, error) {
	params.ExternalOrderID = strings.TrimSpace(
		params.ExternalOrderID,
	)

	params.RetailerID = strings.TrimSpace(
		params.RetailerID,
	)

	params.ActorID = strings.TrimSpace(
		params.ActorID,
	)

	if params.ExternalOrderID == "" {
		return nil, ValidationError{
			Field:   "external_order_id",
			Message: "is required",
		}
	}

	if params.RetailerID == "" {
		return nil, ValidationError{
			Field:   "retailer_id",
			Message: "is required",
		}
	}

	if params.ActorID == "" {
		return nil, ValidationError{
			Field:   "actor_id",
			Message: "is required",
		}
	}

	if len(params.Items) == 0 {
		return nil, ValidationError{
			Field:   "items",
			Message: "must contain at least one item",
		}
	}

	normalizedItems := make(
		[]OrderItem,
		len(params.Items),
	)

	for index, item := range params.Items {
		item.SKU = strings.TrimSpace(item.SKU)
		item.ProductName = strings.TrimSpace(
			item.ProductName,
		)

		if item.SKU == "" {
			return nil, ValidationError{
				Field: fmt.Sprintf(
					"items[%d].sku",
					index,
				),
				Message: "is required",
			}
		}

		if item.ProductName == "" {
			return nil, ValidationError{
				Field: fmt.Sprintf(
					"items[%d].product_name",
					index,
				),
				Message: "is required",
			}
		}

		if item.Quantity <= 0 {
			return nil, ValidationError{
				Field: fmt.Sprintf(
					"items[%d].quantity",
					index,
				),
				Message: "must be greater than zero",
			}
		}

		if item.UnitPrice < 0 {
			return nil, ValidationError{
				Field: fmt.Sprintf(
					"items[%d].unit_price_cents",
					index,
				),
				Message: "cannot be negative",
			}
		}

		normalizedItems[index] = item
	}

	params.Items = normalizedItems

	created, err := s.repository.Create(
		ctx,
		params,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"create order: %w",
			err,
		)
	}

	return created, nil
}

// GetByID retrieves an order by its ID.
func (s *Service) GetByID(
	ctx context.Context,
	orderID string,
) (*Order, error) {
	orderID = strings.TrimSpace(orderID)

	if orderID == "" {
		return nil, ValidationError{
			Field:   "order_id",
			Message: "is required",
		}
	}

	found, err := s.repository.GetByID(
		ctx,
		orderID,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"retrieve order: %w",
			err,
		)
	}

	return found, nil
}

// TransitionStatus validates and applies an order lifecycle transition.
func (s *Service) TransitionStatus(
	ctx context.Context,
	orderID string,
	request TransitionRequest,
) (*Order, error) {
	orderID = strings.TrimSpace(orderID)

	if orderID == "" {
		return nil, ValidationError{
			Field:   "order_id",
			Message: "is required",
		}
	}

	request.TargetStatus = Status(
		strings.ToUpper(
			strings.TrimSpace(
				request.TargetStatus.String(),
			),
		),
	)

	request.ActorID = strings.TrimSpace(
		request.ActorID,
	)

	request.Reason = strings.TrimSpace(
		request.Reason,
	)

	request.SupplierID = strings.TrimSpace(
		request.SupplierID,
	)

	request.Carrier = strings.TrimSpace(
		request.Carrier,
	)

	request.TrackingNumber = strings.TrimSpace(
		request.TrackingNumber,
	)

	request.ReturnReason = strings.TrimSpace(
		request.ReturnReason,
	)

	if request.ActorID == "" {
		return nil, ValidationError{
			Field:   "actor_id",
			Message: "is required",
		}
	}

	currentOrder, err := s.repository.GetByID(
		ctx,
		orderID,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"retrieve order before transition: %w",
			err,
		)
	}

	previousStatus := currentOrder.Status
	previousVersion := currentOrder.Version

	// Create a copy so the retrieved order is not mutated if the
	// database operation later fails.
	nextOrder := *currentOrder

	if err := nextOrder.ApplyTransition(
		request,
	); err != nil {
		return nil, err
	}

	auditReason := request.Reason

	if auditReason == "" {
		auditReason = defaultTransitionReason(
			request.TargetStatus,
			request.ReturnReason,
		)
	}

	updatedOrder, err := s.repository.Transition(
		ctx,
		TransitionOrderParams{
			OrderID:         currentOrder.ID,
			ExpectedVersion: previousVersion,

			FromStatus: previousStatus,
			ToStatus:   nextOrder.Status,

			SupplierID:     nextOrder.SupplierID,
			Carrier:        nextOrder.Carrier,
			TrackingNumber: nextOrder.TrackingNumber,
			ReturnReason:   nextOrder.ReturnReason,

			ActorID: request.ActorID,
			Reason:  auditReason,
		},
	)

	if err != nil {
		return nil, fmt.Errorf(
			"transition order status: %w",
			err,
		)
	}

	// Order items do not change during a status transition.
	updatedOrder.Items = append(
		[]OrderItem(nil),
		currentOrder.Items...,
	)

	return updatedOrder, nil
}

func defaultTransitionReason(
	targetStatus Status,
	returnReason string,
) string {
	switch targetStatus {
	case StatusAllocated:
		return "order allocated"

	case StatusShipped:
		return "order shipped"

	case StatusReturned:
		if returnReason != "" {
			return returnReason
		}

		return "order returned"

	default:
		return "order status updated"
	}
}

// GetHistory retrieves an order's complete lifecycle history.
func (s *Service) GetHistory(
	ctx context.Context,
	orderID string,
) ([]StatusHistory, error) {
	orderID = strings.TrimSpace(orderID)

	if orderID == "" {
		return nil, ValidationError{
			Field:   "order_id",
			Message: "is required",
		}
	}

	history, err := s.repository.GetHistory(
		ctx,
		orderID,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"retrieve order history: %w",
			err,
		)
	}

	return history, nil
}
