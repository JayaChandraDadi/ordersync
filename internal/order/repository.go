package order

import "context"

// CreateOrderParams contains the data required to persist a new order.
type CreateOrderParams struct {
	ExternalOrderID string
	RetailerID      string
	ActorID         string
	Items           []OrderItem
}

// TransitionOrderParams contains the final order values and the
// previous version required for optimistic concurrency control.
type TransitionOrderParams struct {
	OrderID         string
	ExpectedVersion int64

	FromStatus Status
	ToStatus   Status

	SupplierID     string
	Carrier        string
	TrackingNumber string
	ReturnReason   string

	ActorID string
	Reason  string
}

// Repository defines the persistence operations required by the service.
type Repository interface {
	Create(
		ctx context.Context,
		params CreateOrderParams,
	) (*Order, error)

	GetByID(
		ctx context.Context,
		orderID string,
	) (*Order, error)

	Transition(
		ctx context.Context,
		params TransitionOrderParams,
	) (*Order, error)
	GetHistory(
		ctx context.Context,
		orderID string,
	) ([]StatusHistory, error)
}
