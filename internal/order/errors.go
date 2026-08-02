package order

import (
	"errors"
	"fmt"
)

var (
	ErrNilOrder = errors.New("order cannot be nil")

	ErrOrderNotFound = errors.New(
		"order not found",
	)

	ErrDuplicateOrder = errors.New(
		"an order with this retailer and external order ID already exists",
	)

	ErrOrderVersionConflict = errors.New(
		"the order was modified by another request",
	)
)

// InvalidStatusError is returned when an unsupported status is provided.
type InvalidStatusError struct {
	Status Status
}

func (e InvalidStatusError) Error() string {
	return fmt.Sprintf(
		"invalid order status %q",
		e.Status,
	)
}

// InvalidTransitionError is returned when an order cannot move
// directly from one status to another.
type InvalidTransitionError struct {
	From Status
	To   Status
}

func (e InvalidTransitionError) Error() string {
	return fmt.Sprintf(
		"cannot transition order from %s to %s",
		e.From,
		e.To,
	)
}

// MissingFieldError is returned when a transition requires information
// that was not provided.
type MissingFieldError struct {
	Field  string
	Status Status
}

func (e MissingFieldError) Error() string {
	return fmt.Sprintf(
		"%s is required when transitioning an order to %s",
		e.Field,
		e.Status,
	)
}

// ValidationError represents invalid application input.
type ValidationError struct {
	Field   string
	Message string
}

func (e ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}

	return fmt.Sprintf(
		"%s: %s",
		e.Field,
		e.Message,
	)
}
