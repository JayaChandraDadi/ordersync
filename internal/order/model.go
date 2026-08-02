package order

import "time"

// Order represents the current state of a customer order.
type Order struct {
	ID              string
	ExternalOrderID string
	RetailerID      string
	SupplierID      string
	Status          Status
	Carrier         string
	TrackingNumber  string
	ReturnReason    string
	Version         int64
	Items           []OrderItem
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// StatusHistory represents one immutable order lifecycle event.
type StatusHistory struct {
	ID         int64
	OrderID    string
	FromStatus Status
	ToStatus   Status
	ActorID    string
	Reason     string
	Metadata   map[string]any
	CreatedAt  time.Time
}

// OrderItem represents one product included in an order.
//
// UnitPrice is stored in cents.
// For example, $49.99 is stored as 4999.
type OrderItem struct {
	ID          string
	OrderID     string
	SKU         string
	ProductName string
	Quantity    int
	UnitPrice   int64
}

// TransitionRequest contains the information needed to change an order status.
type TransitionRequest struct {
	TargetStatus   Status
	SupplierID     string
	Carrier        string
	TrackingNumber string
	ReturnReason   string
	ActorID        string
	Reason         string
}
