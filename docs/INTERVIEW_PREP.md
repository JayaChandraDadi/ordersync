# OrderSync Interview Preparation

## 30-second explanation

OrderSync is a Go and PostgreSQL REST API that manages an order through placed, allocated, shipped, and returned states. I implemented the lifecycle as a domain state machine, wrote order and audit updates in one transaction, and used version-based conditional updates to prevent concurrent requests from overwriting each other. I also added integration tests, race and concurrency tests, structured logging, health checks, Docker packaging, and a benchmark comparing row locking with optimistic updates.

## 60-second explanation

OrderSync models a commerce fulfillment workflow between a retailer and supplier. A retailer creates an order in the placed state, the order is allocated to a supplier, shipped with carrier and tracking information, and optionally returned with a reason. I separated HTTP, service, domain, and repository responsibilities so the business rules are independently testable.

Every successful transition updates the current order and inserts an immutable audit event in the same PostgreSQL transaction. To prevent lost updates, each order has a version number. A transition uses the version and status originally read by the service, and the update succeeds only if those values still match. When two requests use the same stale version, one succeeds and the other receives a version conflict.

I validated the behavior with unit tests, real PostgreSQL and HTTP integration tests, deterministic goroutine concurrency tests, and the Go race detector. I also compared an initial `SELECT FOR UPDATE` implementation with the conditional-update design and documented the measured throughput and latency difference.

## Architecture answer

```text
HTTP Handler
    ↓
Order Service
    ↓
Domain State Machine
    ↓
Repository Interface
    ↓
PostgreSQL Repository
```

The handler owns HTTP and JSON. The service coordinates application workflow. The domain layer owns transition rules. The repository owns SQL and transactions.

## Why use a state machine?

A text status column alone does not enforce business order.

The state machine prevents invalid operations such as:

```text
PLACED → SHIPPED
RETURNED → SHIPPED
```

It also enforces transition-specific requirements:

- Allocation requires a supplier
- Shipment requires a carrier and tracking number
- Return requires a reason

## How does concurrency control work?

Every order has a version.

```text
PLACED/version 1
ALLOCATED/version 2
SHIPPED/version 3
```

The update includes:

```sql
WHERE id = $1
  AND version = $2
  AND status = $3
```

If another request updates the order first, the stale request affects zero rows and returns `ORDER_VERSION_CONFLICT`.

## What is a lost update?

Two requests read the same old order. Request A writes a new value. Request B then writes using stale information and silently overwrites Request A.

The version check detects this instead of allowing it.

## Why is the audit insert in the same transaction?

Without one transaction, the system could store:

```text
Order status = SHIPPED
No SHIPPED audit event
```

or the reverse.

The transaction guarantees both changes commit together or both roll back.

## Why not use only SELECT FOR UPDATE?

`SELECT FOR UPDATE` is correct, but competing stale requests first wait for the row lock before learning that their version is outdated. The optimized implementation performs the version check inside the update itself and removes the separate locking read.

## How did you test concurrency?

I used goroutines that attempted the same transition with the same expected version. A test barrier ensured multiple HTTP requests read the same initial state before being released. The tests verified:

- One success
- Remaining requests return version conflicts
- Final version increases once
- One transition audit event is inserted
- The race detector reports no Go memory races

## How did you test rollback?

I deliberately inserted an item with an invalid quantity so PostgreSQL rejected the item insert. The test then verified that the order, item, and audit record were all absent, proving the creation transaction rolled back completely.

## What would you add next?

Strong extensions would be:

- Idempotency keys for retried create requests
- Pagination and filtering for order lists
- Authentication and authorization
- Outbox events for Kafka or another broker
- Metrics and tracing
- EDI or supplier connector adapters
- Inventory reservation
- Cancellation and partial-return workflows

## Resume bullet verification

### Bullet 1

> Built a Go service managing order lifecycle state transitions with a PostgreSQL-backed audit log, enforcing valid transitions at the API layer and rejecting invalid state changes with descriptive errors.

Evidence:

- Domain state machine
- Transition validation
- Structured HTTP errors
- Immutable audit table
- Atomic order and history transaction

### Bullet 2

> Wrote integration tests for every state transition path and deployed the service in Docker with a health endpoint and structured request logging.

Evidence:

- Unit and integration tests
- Complete lifecycle HTTP test
- Dockerfile and Compose
- Liveness and readiness endpoints
- Request IDs and JSON logs

### Bullet 3

> Benchmarked the state-transition API under concurrent load, identified a lock-contention hotspot, and narrowed the transaction scope.

Evidence:

- Row-lock baseline
- Optimized conditional update
- Repeatable benchmark workload
- JSON and Markdown comparison reports

Use the actual stable benchmark percentage in the final resume.
