# OrderSync Operational Runbook

## Start the complete stack

```bash
docker compose up --build
```

Check status:

```bash
docker compose ps
```

Expected services:

```text
ordersync-db
ordersync-migrate
ordersync-api
```

## Health checks

```bash
curl -i http://localhost:8080/health/live
curl -i http://localhost:8080/health/ready
```

## View API logs

```bash
docker compose logs -f api
```

## View PostgreSQL logs

```bash
docker compose logs -f db
```

## Open a database shell

```bash
docker compose exec db psql -U ordersync -d ordersync
```

Useful commands:

```sql
\dt
SELECT id, external_order_id, status, version FROM orders;
SELECT * FROM order_status_history ORDER BY id;
\q
```

## API cannot connect to PostgreSQL

Check published ports:

```bash
docker compose ps
```

For Go running directly on macOS:

```text
localhost:5433
```

For the API running inside Docker Compose:

```text
db:5432
```

Check the active URL:

```bash
echo $DATABASE_URL
```

Run locally with an explicit URL:

```bash
DATABASE_URL="postgres://ordersync:ordersync@localhost:5433/ordersync?sslmode=disable" \
go run ./cmd/api
```

## PostgreSQL role does not exist

The volume may have been initialized with different credentials.

For a disposable local environment:

```bash
docker compose down -v
docker compose up -d db
make migrate-up
```

This deletes local PostgreSQL data.

## Migration says tables already exist

Use the migration container through Docker Compose, or reset the disposable database:

```bash
docker compose down -v
docker compose up --build
```

For integration tests:

```bash
make test-db-reset
```

## Port 5432 conflict

OrderSync publishes PostgreSQL on host port 5433:

```yaml
ports:
  - "5433:5432"
```

This avoids conflicting with a PostgreSQL installation already running on macOS.

## Port 8080 conflict

Find the process:

```bash
lsof -i :8080
```

Stop it or run OrderSync on another port:

```bash
HTTP_PORT=8081 go run ./cmd/api
```

## Integration-test failure

Reset and rerun:

```bash
make test-db-reset
make test-integration
```

## Concurrency-test failure

Run only concurrency tests:

```bash
make test-concurrency
```

Confirm there is no output containing:

```text
WARNING: DATA RACE
```

## Benchmark reset

```bash
make bench-db-reset
```

Run the comparison:

```bash
make benchmark-all
```

## Graceful shutdown

Press:

```text
Control + C
```

Expected logs:

```text
shutdown signal received
OrderSync server stopped gracefully
```

## Full local cleanup

Keep database data:

```bash
docker compose down
```

Delete database data:

```bash
docker compose down -v
```

Remove generated benchmark reports:

```bash
rm -f benchmarks/results/*.json
rm -f benchmarks/results/*.md
```
