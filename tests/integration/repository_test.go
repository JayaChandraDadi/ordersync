//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/JayaChandraDadi/ordersync/internal/order"
)

func TestRepositoryCreateAndRetrieveOrder(
	t *testing.T,
) {
	resetDatabase(t)

	repository := order.NewPostgresRepository(
		testPool,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	defer cancel()

	created, err := repository.Create(
		ctx,
		order.CreateOrderParams{
			ExternalOrderID: "REPOSITORY-ORDER-1001",
			RetailerID:      "retailer-101",
			ActorID:         "repository-test",
			Items: []order.OrderItem{
				{
					SKU:         "SKU-KEYBOARD",
					ProductName: "Wireless Keyboard",
					Quantity:    2,
					UnitPrice:   4999,
				},
				{
					SKU:         "SKU-MOUSE",
					ProductName: "Wireless Mouse",
					Quantity:    1,
					UnitPrice:   2499,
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

	if created.Status != order.StatusPlaced {
		t.Fatalf(
			"created status = %s, want PLACED",
			created.Status,
		)
	}

	if created.Version != 1 {
		t.Fatalf(
			"created version = %d, want 1",
			created.Version,
		)
	}

	if len(created.Items) != 2 {
		t.Fatalf(
			"created items = %d, want 2",
			len(created.Items),
		)
	}

	found, err := repository.GetByID(
		ctx,
		created.ID,
	)

	if err != nil {
		t.Fatalf(
			"GetByID() returned unexpected error: %v",
			err,
		)
	}

	if found.ExternalOrderID !=
		"REPOSITORY-ORDER-1001" {
		t.Fatalf(
			"external order ID = %q",
			found.ExternalOrderID,
		)
	}

	if len(found.Items) != 2 {
		t.Fatalf(
			"retrieved items = %d, want 2",
			len(found.Items),
		)
	}

	history, err := repository.GetHistory(
		ctx,
		created.ID,
	)

	if err != nil {
		t.Fatalf(
			"GetHistory() returned unexpected error: %v",
			err,
		)
	}

	if len(history) != 1 {
		t.Fatalf(
			"history count = %d, want 1",
			len(history),
		)
	}

	if history[0].FromStatus != "" {
		t.Fatalf(
			"initial from status = %q, want empty",
			history[0].FromStatus,
		)
	}

	if history[0].ToStatus != order.StatusPlaced {
		t.Fatalf(
			"initial to status = %s, want PLACED",
			history[0].ToStatus,
		)
	}
}

func TestRepositoryRejectsDuplicateOrder(
	t *testing.T,
) {
	resetDatabase(t)

	repository := order.NewPostgresRepository(
		testPool,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	defer cancel()

	params := order.CreateOrderParams{
		ExternalOrderID: "DUPLICATE-ORDER-1001",
		RetailerID:      "retailer-101",
		ActorID:         "repository-test",
		Items: []order.OrderItem{
			{
				SKU:         "SKU-100",
				ProductName: "Keyboard",
				Quantity:    1,
				UnitPrice:   4999,
			},
		},
	}

	_, err := repository.Create(
		ctx,
		params,
	)

	if err != nil {
		t.Fatalf(
			"first Create() returned error: %v",
			err,
		)
	}

	_, err = repository.Create(
		ctx,
		params,
	)

	if !errors.Is(
		err,
		order.ErrDuplicateOrder,
	) {
		t.Fatalf(
			"second Create() error = %v, want ErrDuplicateOrder",
			err,
		)
	}

	var orderCount int

	err = testPool.QueryRow(
		ctx,
		`
			SELECT COUNT(*)
			FROM orders
			WHERE retailer_id = $1
			  AND external_order_id = $2
		`,
		params.RetailerID,
		params.ExternalOrderID,
	).Scan(&orderCount)

	if err != nil {
		t.Fatalf(
			"count duplicate orders: %v",
			err,
		)
	}

	if orderCount != 1 {
		t.Fatalf(
			"stored order count = %d, want 1",
			orderCount,
		)
	}
}

func TestRepositoryRollsBackWhenItemInsertFails(
	t *testing.T,
) {
	resetDatabase(t)

	repository := order.NewPostgresRepository(
		testPool,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	defer cancel()

	externalOrderID := "ROLLBACK-ORDER-1001"

	_, err := repository.Create(
		ctx,
		order.CreateOrderParams{
			ExternalOrderID: externalOrderID,
			RetailerID:      "retailer-101",
			ActorID:         "repository-test",
			Items: []order.OrderItem{
				{
					SKU:         "SKU-INVALID",
					ProductName: "Invalid Product",
					Quantity:    0,
					UnitPrice:   4999,
				},
			},
		},
	)

	if err == nil {
		t.Fatal(
			"Create() returned nil, expected database constraint error",
		)
	}

	var orderCount int

	err = testPool.QueryRow(
		ctx,
		`
			SELECT COUNT(*)
			FROM orders
			WHERE external_order_id = $1
		`,
		externalOrderID,
	).Scan(&orderCount)

	if err != nil {
		t.Fatalf(
			"count rolled-back order: %v",
			err,
		)
	}

	if orderCount != 0 {
		t.Fatalf(
			"order count after rollback = %d, want 0",
			orderCount,
		)
	}

	var itemCount int

	err = testPool.QueryRow(
		ctx,
		`
			SELECT COUNT(*)
			FROM order_items
		`,
	).Scan(&itemCount)

	if err != nil {
		t.Fatalf(
			"count items after rollback: %v",
			err,
		)
	}

	if itemCount != 0 {
		t.Fatalf(
			"item count after rollback = %d, want 0",
			itemCount,
		)
	}
}
