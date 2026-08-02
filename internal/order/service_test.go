package order

import (
	"context"
	"errors"
	"testing"
)

type fakeRepository struct {
	createFunction func(
		ctx context.Context,
		params CreateOrderParams,
	) (*Order, error)

	getByIDFunction func(
		ctx context.Context,
		orderID string,
	) (*Order, error)

	transitionFunction func(
		ctx context.Context,
		params TransitionOrderParams,
	) (*Order, error)
	getHistoryFunction func(
		ctx context.Context,
		orderID string,
	) ([]StatusHistory, error)
}

func (f *fakeRepository) GetHistory(
	ctx context.Context,
	orderID string,
) ([]StatusHistory, error) {
	return f.getHistoryFunction(
		ctx,
		orderID,
	)
}
func (f *fakeRepository) Create(
	ctx context.Context,
	params CreateOrderParams,
) (*Order, error) {
	return f.createFunction(ctx, params)
}

func (f *fakeRepository) GetByID(
	ctx context.Context,
	orderID string,
) (*Order, error) {
	return f.getByIDFunction(ctx, orderID)
}
func (f *fakeRepository) Transition(
	ctx context.Context,
	params TransitionOrderParams,
) (*Order, error) {
	return f.transitionFunction(
		ctx,
		params,
	)
}
func TestServiceCreateNormalizesInput(t *testing.T) {
	var received CreateOrderParams

	repository := &fakeRepository{
		createFunction: func(
			ctx context.Context,
			params CreateOrderParams,
		) (*Order, error) {
			received = params

			return &Order{
				ID:              "order-101",
				ExternalOrderID: params.ExternalOrderID,
				RetailerID:      params.RetailerID,
				Status:          StatusPlaced,
				Version:         1,
				Items:           params.Items,
			}, nil
		},
	}

	service := NewService(repository)

	_, err := service.Create(
		context.Background(),
		CreateOrderParams{
			ExternalOrderID: "  external-100  ",
			RetailerID:      "  retailer-10  ",
			ActorID:         "  retailer-api  ",
			Items: []OrderItem{
				{
					SKU:         "  SKU-100  ",
					ProductName: "  Keyboard  ",
					Quantity:    1,
					UnitPrice:   4999,
				},
			},
		},
	)

	if err != nil {
		t.Fatalf(
			"Create() returned unexpected error: %v",
			err,
		)
	}

	if received.ExternalOrderID != "external-100" {
		t.Fatalf(
			"external order ID = %q",
			received.ExternalOrderID,
		)
	}

	if received.RetailerID != "retailer-10" {
		t.Fatalf(
			"retailer ID = %q",
			received.RetailerID,
		)
	}

	if received.Items[0].SKU != "SKU-100" {
		t.Fatalf(
			"item SKU = %q",
			received.Items[0].SKU,
		)
	}
}

func TestServiceCreateValidation(t *testing.T) {
	tests := []struct {
		name   string
		params CreateOrderParams
		field  string
	}{
		{
			name: "missing external order ID",
			params: CreateOrderParams{
				RetailerID: "retailer-10",
				ActorID:    "retailer-api",
				Items: []OrderItem{
					{
						SKU:         "SKU-100",
						ProductName: "Keyboard",
						Quantity:    1,
						UnitPrice:   4999,
					},
				},
			},
			field: "external_order_id",
		},
		{
			name: "missing retailer ID",
			params: CreateOrderParams{
				ExternalOrderID: "external-100",
				ActorID:         "retailer-api",
				Items: []OrderItem{
					{
						SKU:         "SKU-100",
						ProductName: "Keyboard",
						Quantity:    1,
						UnitPrice:   4999,
					},
				},
			},
			field: "retailer_id",
		},
		{
			name: "missing items",
			params: CreateOrderParams{
				ExternalOrderID: "external-100",
				RetailerID:      "retailer-10",
				ActorID:         "retailer-api",
			},
			field: "items",
		},
		{
			name: "invalid quantity",
			params: CreateOrderParams{
				ExternalOrderID: "external-100",
				RetailerID:      "retailer-10",
				ActorID:         "retailer-api",
				Items: []OrderItem{
					{
						SKU:         "SKU-100",
						ProductName: "Keyboard",
						Quantity:    0,
						UnitPrice:   4999,
					},
				},
			},
			field: "items[0].quantity",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := NewService(
				&fakeRepository{
					createFunction: func(
						ctx context.Context,
						params CreateOrderParams,
					) (*Order, error) {
						t.Fatal(
							"repository should not be called",
						)

						return nil, nil
					},
				},
			)

			_, err := service.Create(
				context.Background(),
				test.params,
			)

			if err == nil {
				t.Fatal(
					"Create() returned nil, expected error",
				)
			}

			var validationError ValidationError

			if !errors.As(
				err,
				&validationError,
			) {
				t.Fatalf(
					"error type = %T, want ValidationError",
					err,
				)
			}

			if validationError.Field != test.field {
				t.Fatalf(
					"validation field = %q, want %q",
					validationError.Field,
					test.field,
				)
			}
		})
	}
}
func TestServiceTransitionStatus(t *testing.T) {
	var received TransitionOrderParams

	repository := &fakeRepository{
		getByIDFunction: func(
			ctx context.Context,
			orderID string,
		) (*Order, error) {
			return &Order{
				ID:         orderID,
				RetailerID: "retailer-10",
				Status:     StatusPlaced,
				Version:    1,
				Items: []OrderItem{
					{
						ID:          "item-1",
						SKU:         "SKU-100",
						ProductName: "Keyboard",
						Quantity:    1,
						UnitPrice:   4999,
					},
				},
			}, nil
		},

		transitionFunction: func(
			ctx context.Context,
			params TransitionOrderParams,
		) (*Order, error) {
			received = params

			return &Order{
				ID:         params.OrderID,
				RetailerID: "retailer-10",
				SupplierID: params.SupplierID,
				Status:     params.ToStatus,
				Version:    params.ExpectedVersion + 1,
			}, nil
		},
	}

	service := NewService(repository)

	updated, err := service.TransitionStatus(
		context.Background(),
		"order-101",
		TransitionRequest{
			TargetStatus: StatusAllocated,
			SupplierID:   " supplier-22 ",
			ActorID:      " allocation-service ",
			Reason:       " supplier selected ",
		},
	)

	if err != nil {
		t.Fatalf(
			"TransitionStatus() returned unexpected error: %v",
			err,
		)
	}

	if received.ExpectedVersion != 1 {
		t.Fatalf(
			"expected version = %d, want 1",
			received.ExpectedVersion,
		)
	}

	if received.FromStatus != StatusPlaced {
		t.Fatalf(
			"from status = %s, want %s",
			received.FromStatus,
			StatusPlaced,
		)
	}

	if received.ToStatus != StatusAllocated {
		t.Fatalf(
			"to status = %s, want %s",
			received.ToStatus,
			StatusAllocated,
		)
	}

	if received.SupplierID != "supplier-22" {
		t.Fatalf(
			"supplier ID = %q, want supplier-22",
			received.SupplierID,
		)
	}

	if updated.Version != 2 {
		t.Fatalf(
			"updated version = %d, want 2",
			updated.Version,
		)
	}

	if len(updated.Items) != 1 {
		t.Fatalf(
			"updated item count = %d, want 1",
			len(updated.Items),
		)
	}
}

func TestServiceTransitionStatusRejectsInvalidTransition(
	t *testing.T,
) {
	transitionCalled := false

	repository := &fakeRepository{
		getByIDFunction: func(
			ctx context.Context,
			orderID string,
		) (*Order, error) {
			return &Order{
				ID:      orderID,
				Status:  StatusPlaced,
				Version: 1,
			}, nil
		},

		transitionFunction: func(
			ctx context.Context,
			params TransitionOrderParams,
		) (*Order, error) {
			transitionCalled = true

			return nil, nil
		},
	}

	service := NewService(repository)

	_, err := service.TransitionStatus(
		context.Background(),
		"order-101",
		TransitionRequest{
			TargetStatus:   StatusShipped,
			Carrier:        "UPS",
			TrackingNumber: "1Z123",
			ActorID:        "supplier-api",
		},
	)

	if err == nil {
		t.Fatal(
			"TransitionStatus() returned nil, expected error",
		)
	}

	var transitionError InvalidTransitionError

	if !errors.As(
		err,
		&transitionError,
	) {
		t.Fatalf(
			"error type = %T, want InvalidTransitionError",
			err,
		)
	}

	if transitionCalled {
		t.Fatal(
			"repository transition should not be called",
		)
	}
}
