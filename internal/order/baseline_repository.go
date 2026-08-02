package order

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// TransitionWithRowLock is the baseline transition implementation.
//
// It locks the order row before validating the expected status and version.
// Competing requests must wait until the current transaction finishes.
func (r *PostgresRepository) TransitionWithRowLock(
	ctx context.Context,
	params TransitionOrderParams,
) (*Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf(
			"begin row-lock transition transaction: %w",
			err,
		)
	}

	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const lockOrderQuery = `
		SELECT
			status,
			version
		FROM orders
		WHERE id = $1::UUID
		FOR UPDATE
	`

	var currentStatusValue string
	var currentVersion int64

	err = tx.QueryRow(
		ctx,
		lockOrderQuery,
		params.OrderID,
	).Scan(
		&currentStatusValue,
		&currentVersion,
	)

	if isInvalidUUIDError(err) {
		return nil, ValidationError{
			Field:   "order_id",
			Message: "must be a valid UUID",
		}
	}

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOrderNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"lock order row: %w",
			err,
		)
	}

	currentStatus := Status(currentStatusValue)

	// The request is stale if another transaction already changed
	// either the status or the version.
	if currentVersion != params.ExpectedVersion ||
		currentStatus != params.FromStatus {
		return nil, ErrOrderVersionConflict
	}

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
	var updatedStatusValue string

	err = tx.QueryRow(
		ctx,
		updateOrderQuery,
		params.SupplierID,
		params.ToStatus.String(),
		params.Carrier,
		params.TrackingNumber,
		params.ReturnReason,
		params.OrderID,
	).Scan(
		&updated.ID,
		&updated.ExternalOrderID,
		&updated.RetailerID,
		&updated.SupplierID,
		&updatedStatusValue,
		&updated.Carrier,
		&updated.TrackingNumber,
		&updated.ReturnReason,
		&updated.Version,
		&updated.CreatedAt,
		&updated.UpdatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"update locked order: %w",
			err,
		)
	}

	updated.Status = Status(updatedStatusValue)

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
				$6::BIGINT + 1,

				'strategy',
				'row_lock'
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
		currentVersion,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"insert row-lock transition history: %w",
			err,
		)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf(
			"commit row-lock transition: %w",
			err,
		)
	}

	return &updated, nil
}
