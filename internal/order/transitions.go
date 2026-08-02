package order

import "strings"

// allowedTransitions defines the valid lifecycle paths.
var allowedTransitions = map[Status]map[Status]struct{}{
	StatusPlaced: {
		StatusAllocated: {},
	},
	StatusAllocated: {
		StatusShipped: {},
	},
	StatusShipped: {
		StatusReturned: {},
	},
}

// CanTransition reports whether an order can move directly
// from the current status to the target status.
func CanTransition(from Status, to Status) bool {
	targets, exists := allowedTransitions[from]
	if !exists {
		return false
	}

	_, allowed := targets[to]
	return allowed
}

// ValidateTransition validates the lifecycle rule and all fields
// required by the target status.
func ValidateTransition(
	current Status,
	request TransitionRequest,
) error {
	if !current.IsValid() {
		return InvalidStatusError{
			Status: current,
		}
	}

	if !request.TargetStatus.IsValid() {
		return InvalidStatusError{
			Status: request.TargetStatus,
		}
	}

	if !CanTransition(current, request.TargetStatus) {
		return InvalidTransitionError{
			From: current,
			To:   request.TargetStatus,
		}
	}

	switch request.TargetStatus {
	case StatusAllocated:
		if strings.TrimSpace(request.SupplierID) == "" {
			return MissingFieldError{
				Field:  "supplier_id",
				Status: StatusAllocated,
			}
		}

	case StatusShipped:
		if strings.TrimSpace(request.Carrier) == "" {
			return MissingFieldError{
				Field:  "carrier",
				Status: StatusShipped,
			}
		}

		if strings.TrimSpace(request.TrackingNumber) == "" {
			return MissingFieldError{
				Field:  "tracking_number",
				Status: StatusShipped,
			}
		}

	case StatusReturned:
		if strings.TrimSpace(request.ReturnReason) == "" {
			return MissingFieldError{
				Field:  "return_reason",
				Status: StatusReturned,
			}
		}
	}

	return nil
}

// ApplyTransition validates and applies a transition to an order.
//
// The database layer will increment Version later using an atomic
// conditional update.
func (o *Order) ApplyTransition(request TransitionRequest) error {
	if o == nil {
		return ErrNilOrder
	}

	if err := ValidateTransition(o.Status, request); err != nil {
		return err
	}

	switch request.TargetStatus {
	case StatusAllocated:
		o.SupplierID = strings.TrimSpace(request.SupplierID)

	case StatusShipped:
		o.Carrier = strings.TrimSpace(request.Carrier)
		o.TrackingNumber = strings.TrimSpace(request.TrackingNumber)

	case StatusReturned:
		o.ReturnReason = strings.TrimSpace(request.ReturnReason)
	}

	o.Status = request.TargetStatus

	return nil
}
