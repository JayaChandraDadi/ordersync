package order

// Status represents the current lifecycle state of an order.
type Status string

const (
	StatusPlaced    Status = "PLACED"
	StatusAllocated Status = "ALLOCATED"
	StatusShipped   Status = "SHIPPED"
	StatusReturned  Status = "RETURNED"
)

// IsValid reports whether the status is supported by OrderSync.
func (s Status) IsValid() bool {
	switch s {
	case StatusPlaced,
		StatusAllocated,
		StatusShipped,
		StatusReturned:
		return true
	default:
		return false
	}
}

// String returns the string representation of the status.
func (s Status) String() string {
	return string(s)
}
