# OrderSync Benchmark Comparison

## Workload

- Orders: 200
- Contenders per order: 10
- Workers: 50
- Total attempts: 2000

## Results

| Metric | Baseline row lock | Optimized conditional update |
|---|---:|---:|
| Throughput | 8059.68 attempts/sec | 6971.79 attempts/sec |
| Average latency | 6.132 ms | 7.089 ms |
| p95 latency | 10.275 ms | 9.132 ms |
| Elapsed time | 0.248 sec | 0.287 sec |
| Successful transitions | 200 | 200 |
| Version conflicts | 1800 | 1800 |
| Unexpected errors | 0 | 0 |
| Allocated orders | 200 | 200 |
| Audit events | 400 | 400 |

## Improvement

- Throughput improvement: **-13.50%**
- Average latency reduction: **-15.61%**
- p95 latency reduction: **11.12%**
- Elapsed-time reduction: **-15.60%**
- Correctness matched: **true**

The optimized implementation performs validation before the critical database operation and uses a conditional update based on the expected status and version. Stale requests fail without first performing a separate row-locking query.
