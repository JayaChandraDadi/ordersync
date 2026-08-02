package order

import (
	"strings"
	"testing"
)

func TestCanTransition(t *testing.T) {
	tests := []struct {
		name string
		from Status
		to   Status
		want bool
	}{
		{
			name: "placed to allocated is valid",
			from: StatusPlaced,
			to:   StatusAllocated,
			want: true,
		},
		{
			name: "allocated to shipped is valid",
			from: StatusAllocated,
			to:   StatusShipped,
			want: true,
		},
		{
			name: "shipped to returned is valid",
			from: StatusShipped,
			to:   StatusReturned,
			want: true,
		},
		{
			name: "placed to shipped is invalid",
			from: StatusPlaced,
			to:   StatusShipped,
			want: false,
		},
		{
			name: "shipped to allocated is invalid",
			from: StatusShipped,
			to:   StatusAllocated,
			want: false,
		},
		{
			name: "returned to shipped is invalid",
			from: StatusReturned,
			to:   StatusShipped,
			want: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := CanTransition(test.from, test.to)

			if got != test.want {
				t.Fatalf(
					"CanTransition(%s, %s) = %v, want %v",
					test.from,
					test.to,
					got,
					test.want,
				)
			}
		})
	}
}

func TestValidateTransition(t *testing.T) {
	tests := []struct {
		name          string
		currentStatus Status
		request       TransitionRequest
		wantError     bool
		errorContains string
	}{
		{
			name:          "allocate order with supplier",
			currentStatus: StatusPlaced,
			request: TransitionRequest{
				TargetStatus: StatusAllocated,
				SupplierID:   "supplier-22",
			},
			wantError: false,
		},
		{
			name:          "allocate order without supplier",
			currentStatus: StatusPlaced,
			request: TransitionRequest{
				TargetStatus: StatusAllocated,
			},
			wantError:     true,
			errorContains: "supplier_id is required",
		},
		{
			name:          "ship order with tracking information",
			currentStatus: StatusAllocated,
			request: TransitionRequest{
				TargetStatus:   StatusShipped,
				Carrier:        "UPS",
				TrackingNumber: "1Z123456",
			},
			wantError: false,
		},
		{
			name:          "ship order without carrier",
			currentStatus: StatusAllocated,
			request: TransitionRequest{
				TargetStatus:   StatusShipped,
				TrackingNumber: "1Z123456",
			},
			wantError:     true,
			errorContains: "carrier is required",
		},
		{
			name:          "ship order without tracking number",
			currentStatus: StatusAllocated,
			request: TransitionRequest{
				TargetStatus: StatusShipped,
				Carrier:      "UPS",
			},
			wantError:     true,
			errorContains: "tracking_number is required",
		},
		{
			name:          "return order with reason",
			currentStatus: StatusShipped,
			request: TransitionRequest{
				TargetStatus: StatusReturned,
				ReturnReason: "damaged item",
			},
			wantError: false,
		},
		{
			name:          "return order without reason",
			currentStatus: StatusShipped,
			request: TransitionRequest{
				TargetStatus: StatusReturned,
			},
			wantError:     true,
			errorContains: "return_reason is required",
		},
		{
			name:          "placed order cannot be shipped directly",
			currentStatus: StatusPlaced,
			request: TransitionRequest{
				TargetStatus:   StatusShipped,
				Carrier:        "UPS",
				TrackingNumber: "1Z123456",
			},
			wantError:     true,
			errorContains: "cannot transition order from PLACED to SHIPPED",
		},
		{
			name:          "reject unknown current status",
			currentStatus: Status("UNKNOWN"),
			request: TransitionRequest{
				TargetStatus: StatusAllocated,
				SupplierID:   "supplier-22",
			},
			wantError:     true,
			errorContains: "invalid order status",
		},
		{
			name:          "reject unknown target status",
			currentStatus: StatusPlaced,
			request: TransitionRequest{
				TargetStatus: Status("CANCELLED"),
			},
			wantError:     true,
			errorContains: "invalid order status",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateTransition(
				test.currentStatus,
				test.request,
			)

			if !test.wantError {
				if err != nil {
					t.Fatalf(
						"ValidateTransition() returned unexpected error: %v",
						err,
					)
				}

				return
			}

			if err == nil {
				t.Fatal(
					"ValidateTransition() returned nil, expected an error",
				)
			}

			if !strings.Contains(err.Error(), test.errorContains) {
				t.Fatalf(
					"error %q does not contain %q",
					err.Error(),
					test.errorContains,
				)
			}
		})
	}
}

func TestApplyTransition(t *testing.T) {
	order := &Order{
		ID:              "order-101",
		ExternalOrderID: "retailer-order-500",
		RetailerID:      "retailer-10",
		Status:          StatusPlaced,
		Version:         1,
	}

	request := TransitionRequest{
		TargetStatus: StatusAllocated,
		SupplierID:   "supplier-22",
	}

	err := order.ApplyTransition(request)
	if err != nil {
		t.Fatalf(
			"ApplyTransition() returned unexpected error: %v",
			err,
		)
	}

	if order.Status != StatusAllocated {
		t.Fatalf(
			"order status = %s, want %s",
			order.Status,
			StatusAllocated,
		)
	}

	if order.SupplierID != "supplier-22" {
		t.Fatalf(
			"order supplier ID = %q, want %q",
			order.SupplierID,
			"supplier-22",
		)
	}

	if order.Version != 1 {
		t.Fatalf(
			"order version = %d, want 1",
			order.Version,
		)
	}
}

func TestApplyTransitionDoesNotMutateOrderOnFailure(t *testing.T) {
	order := &Order{
		ID:      "order-101",
		Status:  StatusPlaced,
		Version: 1,
	}

	request := TransitionRequest{
		TargetStatus:   StatusShipped,
		Carrier:        "UPS",
		TrackingNumber: "1Z123456",
	}

	err := order.ApplyTransition(request)
	if err == nil {
		t.Fatal(
			"ApplyTransition() returned nil, expected an error",
		)
	}

	if order.Status != StatusPlaced {
		t.Fatalf(
			"order was mutated after failed transition: status = %s",
			order.Status,
		)
	}

	if order.Carrier != "" {
		t.Fatalf(
			"order carrier was mutated after failed transition: %q",
			order.Carrier,
		)
	}

	if order.TrackingNumber != "" {
		t.Fatalf(
			"tracking number was mutated after failed transition: %q",
			order.TrackingNumber,
		)
	}
}

func TestApplyTransitionRejectsNilOrder(t *testing.T) {
	var order *Order

	err := order.ApplyTransition(
		TransitionRequest{
			TargetStatus: StatusAllocated,
			SupplierID:   "supplier-22",
		},
	)

	if err == nil {
		t.Fatal(
			"ApplyTransition() returned nil, expected an error",
		)
	}

	if err != ErrNilOrder {
		t.Fatalf(
			"ApplyTransition() error = %v, want %v",
			err,
			ErrNilOrder,
		)
	}
}
