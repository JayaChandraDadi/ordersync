package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/JayaChandraDadi/ordersync/internal/config"
	"github.com/JayaChandraDadi/ordersync/internal/order"
	"github.com/JayaChandraDadi/ordersync/internal/platform/database"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(
			os.Stderr,
			"load configuration: %v\n",
			err,
		)

		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)

	defer cancel()

	pool, err := database.NewPool(
		ctx,
		cfg.DatabaseURL,
	)

	if err != nil {
		fmt.Fprintf(
			os.Stderr,
			"connect to database: %v\n",
			err,
		)

		os.Exit(1)
	}

	defer pool.Close()

	repository := order.NewPostgresRepository(pool)

	externalOrderID := "DUPLICATE-TEST-100"

	created, err := repository.Create(
		ctx,
		order.CreateOrderParams{
			ExternalOrderID: externalOrderID,
			RetailerID:      "retailer-demo",
			ActorID:         "step3-dbcheck",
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
		fmt.Fprintf(
			os.Stderr,
			"create order: %v\n",
			err,
		)

		os.Exit(1)
	}

	fmt.Printf(
		"Created order: id=%s status=%s version=%d items=%d\n",
		created.ID,
		created.Status,
		created.Version,
		len(created.Items),
	)

	found, err := repository.GetByID(
		ctx,
		created.ID,
	)

	if err != nil {
		fmt.Fprintf(
			os.Stderr,
			"retrieve order: %v\n",
			err,
		)

		os.Exit(1)
	}

	fmt.Printf(
		"Retrieved order: id=%s external_id=%s retailer=%s status=%s version=%d items=%d\n",
		found.ID,
		found.ExternalOrderID,
		found.RetailerID,
		found.Status,
		found.Version,
		len(found.Items),
	)

	for index, item := range found.Items {
		fmt.Printf(
			"Item %d: sku=%s quantity=%d price_cents=%d\n",
			index+1,
			item.SKU,
			item.Quantity,
			item.UnitPrice,
		)
	}
}
