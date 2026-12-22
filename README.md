<img width="557" height="313" alt="icon" src="https://github.com/user-attachments/assets/0e360972-8b15-47e8-96bf-3cf5bda0c3e2" />


# k6 - Go HTTP Benchmark Lab

A small, hands-on lab I built for developers who are new to k6 and want to learn how to benchmark HTTP endpoints in Go.

The goal is to explore the trade-offs of concurrency and parallelism in real workloads. By comparing direct execution with worker pools and parallel computation, you can see how adding concurrency patterns can improve performance in some scenarios, offer no benefit in others, or even reduce throughput and increase latency when their overhead outweighs the benefits.

Four GET endpoints, four standalone k6 scripts, and no external Go dependencies.

## Related article

I published the results of my initial benchmarks and discussed the trade-offs observed in this lab on LinkedIn:

[¿Más goroutines, más rendimiento?](https://www.linkedin.com/pulse/mas-goroutines-rendimiento-v%C3%ADctor-santiago-mart%C3%ADnez-picardo-u4aee/) (in Spanish).

## Workloads

| Path | Default n | Execution |
| --- | ---: | --- |
| /simple/sequential | 10000 | Lightweight checksum loop inline in the handler |
| /simple/pool | 10000 | Same checksum, submitted as one job to a shared pool |
| /primes/sequential | 100000 | Count primes from 2 through n using trial division |
| /primes/parallel | 100000 | Same algorithm and range, divided into up to 16 independent jobs |

Same query parameter `n` within each pair yields the same JSON response (`n` and `result`). No caching, per-request logs, or sleeps. All four endpoints share one HTTP server and one persistent pool of 16 worker goroutines. The queue holds 256 jobs and applies backpressure when full.

**Thread terminology:** `GOMAXPROCS=8` allows 8 Go execution slots simultaneously; it does not reserve 8 fixed OS threads or cap the process's total OS thread count. The Go scheduler multiplexes 16 pool workers onto available execution slots. Even the sequential endpoints execute in net/http's own goroutines; sequential means no extra application goroutines for the requested work. Multiple HTTP requests still execute concurrently.

## Run

Install Go (1.21+) and k6. From the project directory:

```sh
go test ./...
go build -o server .
```

On Linux/macOS:
```sh
./server
```

On Windows (PowerShell):
```powershell
go build -o server.exe .
.\server.exe
```

Default address: `127.0.0.1:8080`. Use `-addr 0.0.0.0:8080` for testing from another machine on a trusted LAN. Use `-procs 8` or change the execution slots for additional experiments; default is 8 for every endpoint.

Smoke test:
```sh
curl http://127.0.0.1:8080/primes/sequential?n=100000
curl http://127.0.0.1:8080/primes/parallel?n=100000
```
Both should return `{"n":100000,"result":9592}`.

## k6

Run each separately, not concurrently:

```sh
k6 run k6/simple-sequential.js
k6 run k6/simple-pool.js
k6 run k6/primes-sequential.js
k6 run k6/primes-parallel.js
```

Defaults: 50 concurrent VUs, 30 seconds; no sleep. Increase or vary load with:

```sh
k6 run -e VUS=1 -e DURATION=30s k6/primes-parallel.js
k6 run -e VUS=200 -e DURATION=60s k6/primes-parallel.js
k6 run -e VUS=200 -e DURATION=60s -e N=200000 k6/primes-parallel.js
k6 run -e BASE_URL=http://192.168.1.10:8080 k6/simple-pool.js
```

For fair comparison use the same VUS, DURATION and N per pair. Repeat at VUS=1, 8, 16, 50, 100, 200, 500. Allow warm-up and repeat each run. Run k6 on a separate machine if possible, and monitor CPU utilization of both the server and load generator. The scripts use fixed concurrency; reported requests/sec are achieved throughput, not a configured request rate.

Compare `http_reqs` (RPS), `http_req_duration` (especially p95/p99), and `http_req_failed` (threshold <1%). The highest useful RPS is the highest sustained rate meeting your latency and error requirements, not merely the largest number.

## Expected trade-offs (hypotheses, not benchmark results)

- Lightweight inline work may beat the pool due to queue and channel overhead.
- With a single request, prime parallelism may reduce latency, since up to 8 workers can execute at once.
- Under high HTTP concurrency, inline prime requests already use multiple CPU execution slots. The parallel pool is not guaranteed to increase total RPS; scheduling, queueing, uneven prime chunk costs and contention can offset benefits.
- The service is intentionally a local benchmark and is not production-hardened.
