package order

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresRepository stores and retrieves orders using PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository creates a PostgreSQL order repository.
func NewPostgresRepository(
	pool *pgxpool.Pool,
) *PostgresRepository {
	return &PostgresRepository{
		pool: pool,
	}
}

// Create inserts an order, its items, and its first audit event
// in one database transaction.
func (r *PostgresRepository) Create(
	ctx context.Context,
	params CreateOrderParams,
) (*Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf(
			"begin create-order transaction: %w",
			err,
		)
	}

	// Rollback is harmless after a successful commit.
	// It protects us when any earlier operation fails.
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const insertOrderQuery = `
		INSERT INTO orders (
			external_order_id,
			retailer_id,
			status,
			version
		)
		VALUES ($1, $2, $3, 1)
		RETURNING
			id::TEXT,
			external_order_id,
			retailer_id,
			COALESCE(supplier_id, ''),
			status,
			COALESCE(carrier, ''),
			COALESCE(tracking_number, ''),
			COALESCE(return_reason, ''),
			version,
			created_at,
			updated_at
	`

	var created Order
	var statusValue string

	err = tx.QueryRow(
		ctx,
		insertOrderQuery,
		params.ExternalOrderID,
		params.RetailerID,
		StatusPlaced.String(),
	).Scan(
		&created.ID,
		&created.ExternalOrderID,
		&created.RetailerID,
		&created.SupplierID,
		&statusValue,
		&created.Carrier,
		&created.TrackingNumber,
		&created.ReturnReason,
		&created.Version,
		&created.CreatedAt,
		&created.UpdatedAt,
	)

	if err != nil {
		if isDuplicateOrderError(err) {
			return nil, ErrDuplicateOrder
		}

		return nil, fmt.Errorf(
			"insert order: %w",
			err,
		)
	}

	created.Status = Status(statusValue)
	created.Items = make(
		[]OrderItem,
		0,
		len(params.Items),
	)

	const insertItemQuery = `
		INSERT INTO order_items (
			order_id,
			position,
			sku,
			product_name,
			quantity,
			unit_price_cents
		)
		VALUES (
			$1::UUID,
			$2,
			$3,
			$4,
			$5,
			$6
		)
		RETURNING
			id::TEXT,
			order_id::TEXT
	`

	for index, item := range params.Items {
		createdItem := item

		err = tx.QueryRow(
			ctx,
			insertItemQuery,
			created.ID,
			index+1,
			item.SKU,
			item.ProductName,
			item.Quantity,
			item.UnitPrice,
		).Scan(
			&createdItem.ID,
			&createdItem.OrderID,
		)

		if err != nil {
			return nil, fmt.Errorf(
				"insert order item at position %d: %w",
				index+1,
				err,
			)
		}

		created.Items = append(
			created.Items,
			createdItem,
		)
	}

	const insertHistoryQuery = `
		INSERT INTO order_status_history (
			order_id,
			from_status,
			to_status,
			actor_id,
			reason,
			metadata
		)
		VALUES (
			$1::UUID,
			NULL,
			$2,
			$3,
			'order created',
			'{}'::JSONB
		)
	`

	_, err = tx.Exec(
		ctx,
		insertHistoryQuery,
		created.ID,
		StatusPlaced.String(),
		params.ActorID,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"insert initial order history: %w",
			err,
		)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf(
			"commit create-order transaction: %w",
			err,
		)
	}

	return &created, nil
}

// GetByID retrieves one order and all of its items.
func (r *PostgresRepository) GetByID(
	ctx context.Context,
	orderID string,
) (*Order, error) {
	const getOrderQuery = `
		SELECT
			id::TEXT,
			external_order_id,
			retailer_id,
			COALESCE(supplier_id, ''),
			status,
			COALESCE(carrier, ''),
			COALESCE(tracking_number, ''),
			COALESCE(return_reason, ''),
			version,
			created_at,
			updated_at
		FROM orders
		WHERE id = $1::UUID
	`

	var found Order
	var statusValue string

	err := r.pool.QueryRow(
		ctx,
		getOrderQuery,
		orderID,
	).Scan(
		&found.ID,
		&found.ExternalOrderID,
		&found.RetailerID,
		&found.SupplierID,
		&statusValue,
		&found.Carrier,
		&found.TrackingNumber,
		&found.ReturnReason,
		&found.Version,
		&found.CreatedAt,
		&found.UpdatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOrderNotFound
	}

	if isInvalidUUIDError(err) {
		return nil, ValidationError{
			Field:   "order_id",
			Message: "must be a valid UUID",
		}
	}

	if err != nil {
		return nil, fmt.Errorf(
			"query order by ID: %w",
			err,
		)
	}

	found.Status = Status(statusValue)

	const getItemsQuery = `
		SELECT
			id::TEXT,
			order_id::TEXT,
			sku,
			product_name,
			quantity,
			unit_price_cents
		FROM order_items
		WHERE order_id = $1::UUID
		ORDER BY position
	`

	rows, err := r.pool.Query(
		ctx,
		getItemsQuery,
		orderID,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"query order items: %w",
			err,
		)
	}

	defer rows.Close()

	found.Items = make([]OrderItem, 0)

	for rows.Next() {
		var item OrderItem

		if err := rows.Scan(
			&item.ID,
			&item.OrderID,
			&item.SKU,
			&item.ProductName,
			&item.Quantity,
			&item.UnitPrice,
		); err != nil {
			return nil, fmt.Errorf(
				"scan order item: %w",
				err,
			)
		}

		found.Items = append(
			found.Items,
			item,
		)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf(
			"iterate order items: %w",
			err,
		)
	}

	return &found, nil
}

// isDuplicateOrderError checks for the specific PostgreSQL
// unique constraint protecting retailer order IDs.
func isDuplicateOrderError(err error) bool {
	var postgresError *pgconn.PgError

	if !errors.As(err, &postgresError) {
		return false
	}

	return postgresError.Code == "23505" &&
		postgresError.ConstraintName ==
			"orders_retailer_external_unique"
}
func isInvalidUUIDError(err error) bool {
	var postgresError *pgconn.PgError

	if !errors.As(err, &postgresError) {
		return false
	}

	return postgresError.Code == "22P02"
}
