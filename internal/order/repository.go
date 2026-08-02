package order

import "context"

// CreateOrderParams contains the data required to persist a new order.
type CreateOrderParams struct {
	ExternalOrderID string
	RetailerID      string
	ActorID         string
	Items           []OrderItem
}

// Repository defines the persistence behavior required by the order domain.
type Repository interface {
	Create(
		ctx context.Context,
		params CreateOrderParams,
	) (*Order, error)

	GetByID(
		ctx context.Context,
		orderID string,
	) (*Order, error)
}
