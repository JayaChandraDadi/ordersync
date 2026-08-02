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
