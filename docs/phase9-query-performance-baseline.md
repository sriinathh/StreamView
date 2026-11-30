# StreamView Phase 9: Query Engine Optimization — Performance Baseline

## 1. Environment & Setup

- **Operating System:** Windows 11 (windows/amd64)
- **CPU:** 11th Gen Intel(R) Core(TM) i3-1125G4 @ 2.00GHz (4 Cores, 8 Threads)
- **Go Version:** go1.26.5 windows/amd64
- **PostgreSQL Database:** PostgreSQL 16 (Localhost:5432, Pool: MaxOpenConns=25, MaxIdleConns=5)
- **Redis Cache:** Redis 7 (Localhost:6379, DialTimeout=5s, Pool: default)
- **Benchmark Command:** `go test ./... -run '^$' -bench . -benchmem`

---

## 2. Baseline Measurements

### 2.1. SQL Parser & Tokenizer Benchmarks
| Benchmark Target | Latency | Memory Allocs | Allocations / Op |
| :--- | :--- | :--- | :--- |
| `BenchmarkSQLParse_SimpleSelect` | 849.8 ns/op | 608 B/op | 7 allocs/op |
| `BenchmarkSQLParse_FilteredSelect` | 1,515 ns/op | 1,184 B/op | 12 allocs/op |
| `BenchmarkSQLParse_CreateViewLifetime` | 6,752 ns/op | 5,464 B/op | 30 allocs/op |
| `BenchmarkSQLParse_CreateViewWindowed` | 3,288 ns/op | 2,552 B/op | 19 allocs/op |
| `BenchmarkSQLParse_InvalidSQL` | 946.0 ns/op | 532 B/op | 7 allocs/op |

### 2.2. End-to-End Query Compilation & In-Memory Execution
| Benchmark Target | Dataset Size | Latency | Memory Allocs | Allocations / Op |
| :--- | :--- | :--- | :--- | :--- |
| `BenchmarkSQLExec_SimpleSelect_Small` | 10 rows | 7,745 ns/op | 4,939 B/op | 73 allocs/op |
| `BenchmarkSQLExec_FilteredSelect_Small` | 10 rows | 11,802 ns/op | 5,947 B/op | 92 allocs/op |
| `BenchmarkSQLExec_SimpleSelect_Medium` | 100 rows | 536,707 ns/op | 38,897 B/op | 613 allocs/op |
| `BenchmarkSQLExec_FilteredSelect_Medium` | 100 rows | 65,266 ns/op | 40,705 B/op | 724 allocs/op |
| `BenchmarkSQLExec_FilteredSelect_Large` | 1,000 rows | 1,011,328 ns/op | 386,601 B/op | 7,023 allocs/op |
| `BenchmarkSQLExec_ParallelConcurrentQueries` | 100 rows | 54,439 ns/op | 40,643 B/op | 722 allocs/op |

### 2.3. ViewService Data Retrieval (`GetViewData`)
| Benchmark Target | Dataset Size | Latency | Memory Allocs | Allocations / Op |
| :--- | :--- | :--- | :--- | :--- |
| `BenchmarkGetViewData_10Rows` | 10 rows | 4,447 ns/op | 3,890 B/op | 60 allocs/op |
| `BenchmarkGetViewData_100Rows` | 100 rows | 42,652 ns/op | 37,847 B/op | 600 allocs/op |
| `BenchmarkGetViewData_1000Rows` | 1,000 rows | 518,101 ns/op | 376,614 B/op | 6,001 allocs/op |
| `BenchmarkGetViewData_Concurrent` | 100 rows | 27,994 ns/op | 37,851 B/op | 600 allocs/op |

### 2.4. PostgreSQL Database Persistence Queries
| Benchmark Target | Operation | Latency | Memory Allocs | Allocations / Op |
| :--- | :--- | :--- | :--- | :--- |
| `BenchmarkPostgres_GetByID` | Single PK Lookup | 102,425 ns/op (~102 µs) | 2,842 B/op | 70 allocs/op |
| `BenchmarkPostgres_GetByName` | Single Indexed Lookup | 102,347 ns/op (~102 µs) | 2,841 B/op | 70 allocs/op |
| `BenchmarkPostgres_GetAggregateStates` | 50 Group Rows | 630,682 ns/op (~631 µs) | 90,964 B/op | 1,353 allocs/op |

---

## 3. Bottleneck Analysis & Observations

1. **High Allocation Count per Query:**
   - A single filtered SELECT query on 1,000 rows allocates **7,023 objects (386 KB)** per operation!
   - Every row is rendered into a newly allocated `map[string]any` via `renderRow`, and then another `map[string]any` is created in `executeSelect` for column projection.
2. **Repeated Parsing on Identical Queries:**
   - Every incoming SQL string runs through full lexical tokenization and AST parsing, consuming 850–6,750 ns and 7–30 allocations per query even for identical repeated queries.
3. **O(N) Materialized View Name Resolution:**
   - In `compiler.executeSelect`, view resolution calls `c.viewService.ListViews(ctx)`, which retrieves every registered view in the system and iterates linearly through them.
4. **PostgreSQL Double-Scan on Non-Windowed Views:**
   - In `view_repository.go`, `GetAggregateStates` always queries both `view_aggregate_states` and `view_window_aggregate_states` sequentially, causing 2 database roundtrips even when the target view is a lifetime aggregate view.
5. **JSON Unmarshaling Bottlenecks in Database Layer:**
   - Retrieving 50 aggregate rows from PostgreSQL takes **630 µs and 1,353 allocations** because every row's `group_val` and `accumulators` are individually decoded via `json.Unmarshal`.
