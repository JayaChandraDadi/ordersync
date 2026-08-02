package order

import (
	"context"
	"encoding/json"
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

// Transition atomically updates an order and inserts its audit event.
//
// The update succeeds only when the current database version and status
// still match the values originally read by the service.
func (r *PostgresRepository) Transition(
	ctx context.Context,
	params TransitionOrderParams,
) (*Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf(
			"begin order-transition transaction: %w",
			err,
		)
	}

	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const updateOrderQuery = `
		UPDATE orders
		SET
			supplier_id =
				NULLIF($1::TEXT, ''),

			status =
				$2::TEXT,

			carrier =
				NULLIF($3::TEXT, ''),

			tracking_number =
				NULLIF($4::TEXT, ''),

			return_reason =
				NULLIF($5::TEXT, ''),

			version =
				version + 1,

			updated_at =
				NOW()

		WHERE id = $6::UUID
		  AND version = $7
		  AND status = $8::TEXT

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

	var updated Order
	var statusValue string

	err = tx.QueryRow(
		ctx,
		updateOrderQuery,
		params.SupplierID,
		params.ToStatus.String(),
		params.Carrier,
		params.TrackingNumber,
		params.ReturnReason,
		params.OrderID,
		params.ExpectedVersion,
		params.FromStatus.String(),
	).Scan(
		&updated.ID,
		&updated.ExternalOrderID,
		&updated.RetailerID,
		&updated.SupplierID,
		&statusValue,
		&updated.Carrier,
		&updated.TrackingNumber,
		&updated.ReturnReason,
		&updated.Version,
		&updated.CreatedAt,
		&updated.UpdatedAt,
	)

	if isInvalidUUIDError(err) {
		return nil, ValidationError{
			Field:   "order_id",
			Message: "must be a valid UUID",
		}
	}

	if errors.Is(err, pgx.ErrNoRows) {
		exists, existsErr := orderExistsInTransaction(
			ctx,
			tx,
			params.OrderID,
		)

		if existsErr != nil {
			return nil, existsErr
		}

		if !exists {
			return nil, ErrOrderNotFound
		}

		return nil, ErrOrderVersionConflict
	}

	if err != nil {
		return nil, fmt.Errorf(
			"update order status: %w",
			err,
		)
	}

	updated.Status = Status(statusValue)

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
			$2::TEXT,
			$3::TEXT,
			$4::TEXT,
			NULLIF($5::TEXT, ''),
			jsonb_build_object(
				'previous_version',
				$6::BIGINT,

				'new_version',
				$6::BIGINT + 1
			)
		)
	`

	_, err = tx.Exec(
		ctx,
		insertHistoryQuery,
		params.OrderID,
		params.FromStatus.String(),
		params.ToStatus.String(),
		params.ActorID,
		params.Reason,
		params.ExpectedVersion,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"insert order transition history: %w",
			err,
		)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf(
			"commit order-transition transaction: %w",
			err,
		)
	}

	return &updated, nil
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
func orderExistsInTransaction(
	ctx context.Context,
	tx pgx.Tx,
	orderID string,
) (bool, error) {
	return orderExists(
		ctx,
		tx,
		orderID,
	)
}

// GetHistory retrieves the complete lifecycle history for an order.
func (r *PostgresRepository) GetHistory(
	ctx context.Context,
	orderID string,
) ([]StatusHistory, error) {
	const query = `
		SELECT
			id,
			order_id::TEXT,
			COALESCE(from_status, ''),
			to_status,
			actor_id,
			COALESCE(reason, ''),
			metadata::TEXT,
			created_at
		FROM order_status_history
		WHERE order_id = $1::UUID
		ORDER BY id
	`

	rows, err := r.pool.Query(
		ctx,
		query,
		orderID,
	)

	if isInvalidUUIDError(err) {
		return nil, ValidationError{
			Field:   "order_id",
			Message: "must be a valid UUID",
		}
	}

	if err != nil {
		return nil, fmt.Errorf(
			"query order history: %w",
			err,
		)
	}

	defer rows.Close()

	history := make([]StatusHistory, 0)

	for rows.Next() {
		var event StatusHistory
		var fromStatus string
		var toStatus string
		var metadataJSON string

		err := rows.Scan(
			&event.ID,
			&event.OrderID,
			&fromStatus,
			&toStatus,
			&event.ActorID,
			&event.Reason,
			&metadataJSON,
			&event.CreatedAt,
		)

		if err != nil {
			return nil, fmt.Errorf(
				"scan order-history event: %w",
				err,
			)
		}

		event.FromStatus = Status(fromStatus)
		event.ToStatus = Status(toStatus)
		event.Metadata = make(map[string]any)

		if err := json.Unmarshal(
			[]byte(metadataJSON),
			&event.Metadata,
		); err != nil {
			return nil, fmt.Errorf(
				"decode order-history metadata: %w",
				err,
			)
		}

		history = append(history, event)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf(
			"iterate order history: %w",
			err,
		)
	}

	if len(history) == 0 {
		exists, err := orderExists(
			ctx,
			r.pool,
			orderID,
		)

		if err != nil {
			return nil, err
		}

		if !exists {
			return nil, ErrOrderNotFound
		}
	}

	return history, nil
}

type rowQuerier interface {
	QueryRow(
		ctx context.Context,
		sql string,
		args ...any,
	) pgx.Row
}

func orderExists(
	ctx context.Context,
	queryer rowQuerier,
	orderID string,
) (bool, error) {
	const query = `
		SELECT EXISTS (
			SELECT 1
			FROM orders
			WHERE id = $1::UUID
		)
	`

	var exists bool

	err := queryer.QueryRow(
		ctx,
		query,
		orderID,
	).Scan(&exists)

	if isInvalidUUIDError(err) {
		return false, ValidationError{
			Field:   "order_id",
			Message: "must be a valid UUID",
		}
	}

	if err != nil {
		return false, fmt.Errorf(
			"check whether order exists: %w",
			err,
		)
	}

	return exists, nil
}
