BEGIN;

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    external_order_id TEXT NOT NULL,
    retailer_id TEXT NOT NULL,

    supplier_id TEXT,

    status TEXT NOT NULL DEFAULT 'PLACED'
        CHECK (
            status IN (
                'PLACED',
                'ALLOCATED',
                'SHIPPED',
                'RETURNED'
            )
        ),

    carrier TEXT,
    tracking_number TEXT,
    return_reason TEXT,

    version BIGINT NOT NULL DEFAULT 1
        CHECK (version > 0),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT orders_retailer_external_unique
        UNIQUE (retailer_id, external_order_id)
);

CREATE TABLE order_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    order_id UUID NOT NULL
        REFERENCES orders(id)
        ON DELETE CASCADE,

    position INTEGER NOT NULL
        CHECK (position > 0),

    sku TEXT NOT NULL,
    product_name TEXT NOT NULL,

    quantity INTEGER NOT NULL
        CHECK (quantity > 0),

    unit_price_cents BIGINT NOT NULL
        CHECK (unit_price_cents >= 0),

    CONSTRAINT order_items_position_unique
        UNIQUE (order_id, position)
);

CREATE TABLE order_status_history (
    id BIGSERIAL PRIMARY KEY,

    order_id UUID NOT NULL
        REFERENCES orders(id)
        ON DELETE CASCADE,

    from_status TEXT
        CHECK (
            from_status IS NULL
            OR from_status IN (
                'PLACED',
                'ALLOCATED',
                'SHIPPED',
                'RETURNED'
            )
        ),

    to_status TEXT NOT NULL
        CHECK (
            to_status IN (
                'PLACED',
                'ALLOCATED',
                'SHIPPED',
                'RETURNED'
            )
        ),

    actor_id TEXT NOT NULL,
    reason TEXT,
    metadata JSONB NOT NULL DEFAULT '{}'::JSONB,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX orders_status_index
    ON orders(status);

CREATE INDEX orders_retailer_index
    ON orders(retailer_id);

CREATE INDEX order_items_order_id_index
    ON order_items(order_id);

CREATE INDEX order_status_history_order_id_index
    ON order_status_history(order_id, id);

COMMIT;