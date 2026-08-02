//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/JayaChandraDadi/ordersync/internal/order"
)

func TestRepositoryRowLockBaselineTransition(
	t *testing.T,
) {
	resetDatabase(t)

	repository := order.NewPostgresRepository(
		testPool,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)

	defer cancel()

	created, err := repository.Create(
		ctx,
		order.CreateOrderParams{
			ExternalOrderID: "BASELINE-TEST-1001",
			RetailerID:      "retailer-baseline",
			ActorID:         "baseline-test",
			Items: []order.OrderItem{
				{
					SKU:         "SKU-BASELINE",
					ProductName: "Baseline Product",
					Quantity:    1,
					UnitPrice:   4999,
				},
			},
		},
	)

	if err != nil {
		t.Fatalf(
			"create baseline order: %v",
			err,
		)
	}

	updated, err :=
		repository.TransitionWithRowLock(
			ctx,
			order.TransitionOrderParams{
				OrderID:         created.ID,
				ExpectedVersion: 1,

				FromStatus: order.StatusPlaced,
				ToStatus:   order.StatusAllocated,

				SupplierID: "supplier-baseline",

				ActorID: "baseline-test",
				Reason:  "baseline allocation",
			},
		)

	if err != nil {
		t.Fatalf(
			"baseline transition returned error: %v",
			err,
		)
	}

	if updated.Status != order.StatusAllocated {
		t.Fatalf(
			"updated status = %s, want ALLOCATED",
			updated.Status,
		)
	}

	if updated.Version != 2 {
		t.Fatalf(
			"updated version = %d, want 2",
			updated.Version,
		)
	}

	history, err := repository.GetHistory(
		ctx,
		created.ID,
	)

	if err != nil {
		t.Fatalf(
			"retrieve baseline history: %v",
			err,
		)
	}

	if len(history) != 2 {
		t.Fatalf(
			"history count = %d, want 2",
			len(history),
		)
	}
}
