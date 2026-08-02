package order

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
	Version         int
}

// OrderItem represents one product included in an order.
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
