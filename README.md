# OrderSync

OrderSync is a Go and PostgreSQL REST API for managing order fulfillment through a controlled lifecycle:

```text
PLACED → ALLOCATED → SHIPPED → RETURNED
```

The system enforces valid state transitions, records immutable audit history, prevents concurrent lost updates with optimistic versioning, exposes health and history endpoints, and includes integration, concurrency, race, and performance tests.

## Why this project exists

Commerce platforms must safely coordinate orders between retailers and suppliers. A single order may be created by a retailer, allocated to a supplier, shipped with tracking information, and later returned. OrderSync models that workflow while ensuring that concurrent requests cannot silently overwrite each other.

## Core capabilities

- Create and retrieve orders
- Store multiple order items
- Enforce lifecycle transition rules
- Require supplier, shipment, and return details at the correct stages
- Record every transition in an immutable PostgreSQL audit table
- Update order state and audit history in one transaction
- Detect stale concurrent writes through a version column
- Return structured HTTP errors
- Emit structured JSON logs with request IDs
- Expose liveness and readiness checks
- Run locally or through Docker Compose
- Execute unit, PostgreSQL integration, HTTP integration, concurrency, race, and benchmark tests

## Architecture

```text
Client
  ↓
Request-ID Middleware
  ↓
Structured Logging Middleware
  ↓
Panic-Recovery Middleware
  ↓
HTTP Router
  ↓
Order Handler
  ↓
Order Service
  ↓
Domain State Machine
  ↓
Repository Interface
  ↓
PostgreSQL Repository
  ↓
PostgreSQL
```

The code is organized into four main layers:

| Layer | Responsibility |
|---|---|
| HTTP | Routing, JSON decoding, response encoding, HTTP error mapping |
| Service | Input normalization, application workflow, repository coordination |
| Domain | Order model, status rules, required-field validation, custom errors |
| Repository | SQL, transactions, audit insertion, optimistic concurrency |

See [Architecture](docs/ARCHITECTURE.md) for the complete design.

## Order lifecycle

| Current state | Next state | Required data |
|---|---|---|
| `PLACED` | `ALLOCATED` | `supplier_id` |
| `ALLOCATED` | `SHIPPED` | `carrier`, `tracking_number` |
| `SHIPPED` | `RETURNED` | `return_reason` |

Examples of rejected transitions:

```text
PLACED → SHIPPED
PLACED → RETURNED
SHIPPED → ALLOCATED
RETURNED → SHIPPED
```

## Database model

### `orders`

Stores the current order state.

Important fields:

- `id`
- `external_order_id`
- `retailer_id`
- `supplier_id`
- `status`
- `carrier`
- `tracking_number`
- `return_reason`
- `version`
- `created_at`
- `updated_at`

### `order_items`

Stores products belonging to an order.

### `order_status_history`

Stores immutable lifecycle events such as:

```text
NULL       → PLACED
PLACED     → ALLOCATED
ALLOCATED  → SHIPPED
SHIPPED    → RETURNED
```

The order update and corresponding audit event are committed in the same database transaction.

## Optimistic concurrency control

Every order has a version number.

```text
PLACED       version 1
ALLOCATED    version 2
SHIPPED      version 3
RETURNED     version 4
```

A transition succeeds only when the database still contains the version and status originally read by the service:

```sql
UPDATE orders
SET
    status = $1,
    version = version + 1,
    updated_at = NOW()
WHERE id = $2
  AND version = $3
  AND status = $4;
```

If another request updates the order first, the stale update affects zero rows and OrderSync returns:

```json
{
  "error": {
    "code": "ORDER_VERSION_CONFLICT",
    "message": "the order was modified by another request"
  }
}
```

This prevents lost updates.

## API endpoints

| Method | Endpoint | Purpose |
|---|---|---|
| `GET` | `/` | Service information |
| `GET` | `/health/live` | Process liveness |
| `GET` | `/health/ready` | PostgreSQL readiness |
| `POST` | `/api/v1/orders` | Create an order |
| `GET` | `/api/v1/orders/{orderID}` | Retrieve an order |
| `PATCH` | `/api/v1/orders/{orderID}/status` | Transition order status |
| `GET` | `/api/v1/orders/{orderID}/history` | Retrieve audit history |

## Create an order

```bash
curl -X POST http://localhost:8080/api/v1/orders \
  -H "Content-Type: application/json" \
  -d '{
    "external_order_id": "RETAILER-ORDER-1001",
    "retailer_id": "retailer-101",
    "actor_id": "retailer-api",
    "items": [
      {
        "sku": "SKU-KEYBOARD",
        "product_name": "Wireless Keyboard",
        "quantity": 2,
        "unit_price_cents": 4999
      }
    ]
  }'
```

Initial result:

```text
Status:  PLACED
Version: 1
```

## Allocate an order

```bash
curl -X PATCH http://localhost:8080/api/v1/orders/$ORDER_ID/status \
  -H "Content-Type: application/json" \
  -d '{
    "target_status": "ALLOCATED",
    "supplier_id": "supplier-22",
    "actor_id": "allocation-service",
    "reason": "supplier selected based on inventory availability"
  }'
```

## Ship an order

```bash
curl -X PATCH http://localhost:8080/api/v1/orders/$ORDER_ID/status \
  -H "Content-Type: application/json" \
  -d '{
    "target_status": "SHIPPED",
    "carrier": "UPS",
    "tracking_number": "1Z123456789",
    "actor_id": "supplier-22",
    "reason": "package handed to carrier"
  }'
```

## Return an order

```bash
curl -X PATCH http://localhost:8080/api/v1/orders/$ORDER_ID/status \
  -H "Content-Type: application/json" \
  -d '{
    "target_status": "RETURNED",
    "return_reason": "item arrived damaged",
    "actor_id": "customer-support",
    "reason": "customer return approved"
  }'
```

## Retrieve history

```bash
curl http://localhost:8080/api/v1/orders/$ORDER_ID/history
```

## Run with Docker Compose

```bash
docker compose up --build
```

The services are:

```text
ordersync-db
ordersync-migrate
ordersync-api
```

Verify readiness:

```bash
curl http://localhost:8080/health/ready
```

Stop the system:

```bash
docker compose down
```

Delete local database data:

```bash
docker compose down -v
```

## Run locally

Start PostgreSQL:

```bash
make db-up
```

Apply the migration:

```bash
make migrate-up
```

Run the API:

```bash
DATABASE_URL="postgres://ordersync:ordersync@localhost:5433/ordersync?sslmode=disable" \
go run ./cmd/api
```

## Tests

Run unit tests:

```bash
make test
```

Run PostgreSQL and HTTP integration tests:

```bash
make test-integration
```

Run concurrency tests with the race detector:

```bash
make test-concurrency
```

Run all tests:

```bash
make test-all
```

## Performance benchmark

The project compares two correct concurrency strategies:

1. Baseline: `SELECT ... FOR UPDATE`
2. Optimized: conditional version update

Run the complete comparison:

```bash
make benchmark-all
```

Generated reports:

```text
benchmarks/results/baseline.json
benchmarks/results/optimized.json
benchmarks/results/comparison.json
benchmarks/results/comparison.md
```

Replace the placeholders below with the stable values from repeated benchmark runs:

| Metric | Baseline | Optimized |
|---|---:|---:|
| Throughput | `<BASELINE_ATTEMPTS_PER_SECOND>` | `<OPTIMIZED_ATTEMPTS_PER_SECOND>` |
| Average latency | `<BASELINE_AVG_MS>` | `<OPTIMIZED_AVG_MS>` |
| p95 latency | `<BASELINE_P95_MS>` | `<OPTIMIZED_P95_MS>` |
| Throughput improvement | — | `<IMPROVEMENT_PERCENT>%` |

The optimization removes a separate row-locking read. Stale requests are rejected by the conditional update without waiting to acquire and inspect the row through an earlier `SELECT FOR UPDATE`.

## Operational behavior

Each request receives an `X-Request-ID` header. Application logs include:

- Request ID
- HTTP method
- Path
- Status code
- Response size
- Duration
- Order ID when available
- Error details

Example:

```json
{
  "level": "INFO",
  "msg": "http request completed",
  "request_id": "req-...",
  "method": "PATCH",
  "path": "/api/v1/orders/.../status",
  "status": 200,
  "duration_ms": 18
}
```

See [Runbook](docs/RUNBOOK.md) for debugging and recovery procedures.

## Project structure

```text
ordersync/
├── cmd/
│   ├── api/
│   ├── benchmark/
│   └── benchmarkcompare/
├── internal/
│   ├── config/
│   ├── httpapi/
│   ├── order/
│   └── platform/database/
├── migrations/
├── tests/integration/
├── benchmarks/results/
├── docs/
├── Dockerfile
├── compose.yaml
├── Makefile
├── go.mod
└── README.md
```

## Design principles

- Business rules remain independent of HTTP and PostgreSQL.
- Handlers do not contain SQL.
- Repositories do not return HTTP status codes.
- Failed transitions do not mutate persisted state.
- Order updates and audit events are atomic.
- Database constraints provide defense in depth.
- Benchmark claims must use measured and repeatable results.

## Documentation

- [Architecture](docs/ARCHITECTURE.md)
- [Design decisions](docs/DESIGN_DECISIONS.md)
- [Operational runbook](docs/RUNBOOK.md)
- [Interview preparation](docs/INTERVIEW_PREP.md)
