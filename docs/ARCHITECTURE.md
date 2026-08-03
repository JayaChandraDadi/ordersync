# OrderSync Architecture

## System objective

OrderSync manages the fulfillment lifecycle of a retailer order while preserving correctness under validation failures, database failures, and concurrent updates.

```text
PLACED → ALLOCATED → SHIPPED → RETURNED
```

## Component diagram

```text
┌───────────────────────────┐
│ Client / Retailer System  │
└──────────────┬────────────┘
               │ HTTP / JSON
               ▼
┌───────────────────────────┐
│ Request-ID Middleware     │
├───────────────────────────┤
│ Logging Middleware        │
├───────────────────────────┤
│ Recovery Middleware       │
└──────────────┬────────────┘
               ▼
┌───────────────────────────┐
│ Router                    │
└──────────────┬────────────┘
               ▼
┌───────────────────────────┐
│ Order Handler             │
│ - Decode JSON             │
│ - Map HTTP errors         │
│ - Encode responses        │
└──────────────┬────────────┘
               ▼
┌───────────────────────────┐
│ Order Service             │
│ - Normalize input         │
│ - Coordinate workflow     │
│ - Retrieve current order  │
└──────────────┬────────────┘
               ▼
┌───────────────────────────┐
│ Domain State Machine      │
│ - Validate transition     │
│ - Validate required data  │
│ - Produce proposed state  │
└──────────────┬────────────┘
               ▼
┌───────────────────────────┐
│ Repository Interface      │
└──────────────┬────────────┘
               ▼
┌───────────────────────────┐
│ PostgreSQL Repository     │
│ - SQL                     │
│ - Transactions            │
│ - Version checks          │
│ - Audit insertion         │
└──────────────┬────────────┘
               ▼
┌───────────────────────────┐
│ PostgreSQL                │
│ orders                    │
│ order_items               │
│ order_status_history      │
└───────────────────────────┘
```

## Request flow: create order

```text
POST /api/v1/orders
        ↓
Handler validates JSON structure
        ↓
Service validates required order and item fields
        ↓
Repository begins transaction
        ↓
Insert order with PLACED/version 1
        ↓
Insert order items
        ↓
Insert NULL → PLACED audit event
        ↓
Commit
        ↓
Return HTTP 201
```

If an item insert fails, the transaction rolls back the order, all items, and the initial audit event.

## Request flow: transition order

```text
PATCH /api/v1/orders/{id}/status
        ↓
Service retrieves current order
        ↓
Domain validates current → target state
        ↓
Domain validates transition-specific fields
        ↓
Repository begins transaction
        ↓
Conditional update using expected version and status
        ↓
Insert audit event
        ↓
Commit
        ↓
Return updated order
```

## Concurrency design

Suppose two requests read:

```text
Status:  PLACED
Version: 1
```

Both attempt:

```sql
UPDATE orders
SET status = 'ALLOCATED',
    version = version + 1
WHERE id = $1
  AND version = 1
  AND status = 'PLACED';
```

The first request succeeds and changes the row to version 2. The second request updates zero rows and returns `ORDER_VERSION_CONFLICT`.

This prevents lost updates without keeping a row locked during earlier validation work.

## Atomic audit design

The current order state and audit event must never disagree.

```text
BEGIN
UPDATE orders
INSERT INTO order_status_history
COMMIT
```

If either statement fails, both changes are rolled back.

## Error boundaries

| Layer | Error type |
|---|---|
| Domain | Invalid status, invalid transition, missing transition field |
| Service | Input validation, wrapped repository failures |
| Repository | Not found, duplicate order, version conflict, database errors |
| HTTP | Converts known errors to 400, 404, 409, 500, or 503 |

## Health model

### Liveness

```text
GET /health/live
```

Answers whether the Go process is running.

### Readiness

```text
GET /health/ready
```

Answers whether the application can reach PostgreSQL.

## Deployment model

```text
Docker Compose
├── db
├── migrate
└── api
```

The migration container waits for PostgreSQL, applies the schema if necessary, and exits successfully before the API starts.
