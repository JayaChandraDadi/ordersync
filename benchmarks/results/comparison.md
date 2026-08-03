# OrderSync Benchmark Comparison

## Workload

- Orders: 200
- Contenders per order: 10
- Workers: 50
- Total attempts: 2000

## Results

| Metric | Baseline row lock | Optimized conditional update |
|---|---:|---:|
| Throughput | 8952.18 attempts/sec | 7072.10 attempts/sec |
| Average latency | 5.525 ms | 6.993 ms |
| p95 latency | 9.346 ms | 9.185 ms |
| Elapsed time | 0.223 sec | 0.283 sec |
| Successful transitions | 200 | 200 |
| Version conflicts | 1800 | 1800 |
| Unexpected errors | 0 | 0 |
| Allocated orders | 200 | 200 |
| Audit events | 400 | 400 |

## Improvement

- Throughput improvement: **-21.00%**
- Average latency reduction: **-26.57%**
- p95 latency reduction: **1.72%**
- Elapsed-time reduction: **-26.58%**
- Correctness matched: **true**

The optimized implementation performs validation before the critical database operation and uses a conditional update based on the expected status and version. Stale requests fail without first performing a separate row-locking query.
