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
