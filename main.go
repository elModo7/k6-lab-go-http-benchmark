package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"runtime"
	"strconv"
	"time"
)

const workers = 16

type job struct {
	ctx context.Context
	run func() uint64
	out chan<- uint64
}

type pool struct {
	jobs chan job
}

func newPool() *pool {
	p := &pool{jobs: make(chan job, 256)}
	for i := 0; i < workers; i++ {
		go func() {
			for j := range p.jobs {
				if j.ctx.Err() == nil {
					j.out <- j.run()
				}
			}
		}()
	}
	return p
}

// Each request owns a buffered result channel, so abandoned requests
// cannot block a worker that has already started a calculation.
func (p *pool) execute(ctx context.Context, tasks []func() uint64) (uint64, error) {
	out := make(chan uint64, len(tasks))
	for _, task := range tasks {
		select {
		case p.jobs <- job{ctx: ctx, run: task, out: out}:
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	var total uint64
	for range tasks {
		select {
		case result := <-out:
			total += result
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	return total, nil
}

// A lightweight deterministic CPU workload; overflow is intentional.
func checksum(n int) uint64 {
	var value uint64 = 123456789
	for i := 0; i < n; i++ {
		value ^= value << 13
		value ^= value >> 7
		value ^= value << 17
	}
	return value
}

func isPrime(n int) bool {
	if n < 2 {
		return false
	}
	if n%2 == 0 {
		return n == 2
	}
	for d := 3; d <= n/d; d += 2 {
		if n%d == 0 {
			return false
		}
	}
	return true
}

// Both prime endpoints use the exact same algorithm and cover [2, n].
func countPrimes(start, end int) uint64 {
	var count uint64
	for n := start; n <= end; n++ {
		if isPrime(n) {
			count++
		}
	}
	return count
}

func primeTasks(n int) []func() uint64 {
	tasks := make([]func() uint64, 0, workers)
	size := n - 1
	for i := 0; i < workers; i++ {
		start := 2 + size*i/workers
		end := 1 + size*(i+1)/workers
		if start <= end {
			tasks = append(tasks, func() uint64 {
				return countPrimes(start, end)
			})
		}
	}
	return tasks
}

func parameter(w http.ResponseWriter, r *http.Request, def, max int) (int, bool) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return 0, false
	}
	raw := r.URL.Query().Get("n")
	if raw == "" {
		return def, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 2 || n > max {
		http.Error(w, "invalid n (expected 2.." + strconv.Itoa(max) + ")", http.StatusBadRequest)
		return 0, false
	}
	return n, true
}

type response struct {
	N int `json:"n"`
	Result uint64 `json:"result"`
}

func reply(w http.ResponseWriter, n int, value uint64) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response{N: n, Result: value})
}

func routes(p *pool) http.Handler {
	mux := http.NewServeMux()

	// No extra application goroutines: work runs in the HTTP handler.
	mux.HandleFunc("/simple/sequential", func(w http.ResponseWriter, r *http.Request) {
		n, ok := parameter(w, r, 10000, 10000000)
		if !ok { return }
		reply(w, n, checksum(n))
	})

	// One complete lightweight job per request, across shared pool workers.
	mux.HandleFunc("/simple/pool", func(w http.ResponseWriter, r *http.Request) {
		n, ok := parameter(w, r, 10000, 10000000)
		if !ok { return }
		value, err := p.execute(r.Context(), []func() uint64{
			func() uint64 { return checksum(n) },
		})
		if err != nil { return }
		reply(w, n, value)
	})

	mux.HandleFunc("/primes/sequential", func(w http.ResponseWriter, r *http.Request) {
		n, ok := parameter(w, r, 100000, 1000000)
		if !ok { return }
		reply(w, n, countPrimes(2, n))
	})

	// Split one request into up to 16 independent tasks using the shared pool.
	mux.HandleFunc("/primes/parallel", func(w http.ResponseWriter, r *http.Request) {
		n, ok := parameter(w, r, 100000, 1000000)
		if !ok { return }
		value, err := p.execute(r.Context(), primeTasks(n))
		if err != nil { return }
		reply(w, n, value)
	})

	return mux
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	procs := flag.Int("procs", 8, "GOMAXPROCS (parallel Go execution slots)")
	flag.Parse()
	if *procs < 1 { log.Fatal("procs must be positive") }
	runtime.GOMAXPROCS(*procs)
	p := newPool()
	server := &http.Server{
		Addr: *addr,
		Handler: routes(p),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout: 60 * time.Second,
	}
	log.Printf("listening on %s | GOMAXPROCS=%d | workers=%d", *addr, runtime.GOMAXPROCS(0), workers)
	log.Fatal(server.ListenAndServe())
}
