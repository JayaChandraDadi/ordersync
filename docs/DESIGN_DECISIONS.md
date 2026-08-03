# OrderSync Design Decisions

## 1. Go standard HTTP server

The project uses Go's standard HTTP stack instead of a heavy web framework.

Reasoning:

- Keeps request flow explicit
- Reduces framework-specific abstraction
- Makes middleware and handlers easy to understand
- Supports method-aware routes and path parameters

## 2. PostgreSQL with explicit SQL

The repository uses `pgx` and explicit SQL instead of a large ORM.

Reasoning:

- Transaction boundaries remain visible
- Version checks are easy to inspect
- PostgreSQL errors can be translated precisely
- Locking and benchmark behavior are not hidden

## 3. Layered architecture

The project separates:

```text
HTTP → Service → Domain → Repository
```

Reasoning:

- Business rules remain testable without HTTP or PostgreSQL
- Handlers remain small
- Repository implementations can be replaced in tests
- Errors can be translated at clear boundaries

## 4. Integer money representation

Prices are stored as integer cents.

```text
$49.99 → 4999
```

Reasoning:

- Avoids floating-point rounding errors
- Aligns with common commerce-system practices
- Simplifies comparisons and persistence

## 5. Immutable status history

Order history is append-only.

Reasoning:

- Provides an audit trail
- Supports incident investigation
- Prevents historical events from being silently rewritten

## 6. Atomic order and audit updates

The order update and audit insert use one transaction.

Reasoning:

- Prevents current state without matching history
- Prevents history without matching current state
- Gives all-or-nothing behavior

## 7. Optimistic version control

Each order includes a version column.

Reasoning:

- Detects stale requests
- Prevents lost updates
- Avoids long transaction scope
- Allows PostgreSQL to perform the concurrency check inside the update

## 8. Database constraints in addition to Go validation

PostgreSQL enforces:

- Valid statuses
- Positive quantity
- Non-negative prices
- Positive version numbers
- Unique retailer/external-order pairs

Reasoning:

- Protects data even when writes do not pass through the primary API
- Provides defense in depth

## 9. Separate test and benchmark databases

```text
ordersync
ordersync_test
ordersync_bench
```

Reasoning:

- Integration tests may truncate data
- Benchmarks generate large temporary datasets
- Development data remains isolated

## 10. Baseline and optimized concurrency implementations

The project includes both:

- `SELECT ... FOR UPDATE`
- Conditional version update

Reasoning:

- Demonstrates correctness tradeoffs
- Produces measurable evidence for the optimization
- Makes the performance claim reproducible
