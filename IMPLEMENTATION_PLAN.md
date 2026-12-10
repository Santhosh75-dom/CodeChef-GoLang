# Concurrent Job Processing System — Implementation Plan

Build this **bottom-up**, one package at a time, so each piece can be tested independently before wiring everything together.

---

## Package Overview & Dependency Flow

```text
cmd/server (main.go)
   ├── internal/api      (HTTP routes & JSON handling)
   ├── internal/worker   (Worker pool, channels, retries, WaitGroup)
   └── internal/store    (Thread-safe storage with Mutex)
           └── internal/job  (Core Job struct & statuses — depends on nothing)
```

Keep dependencies flowing **downward** so you never hit circular imports.

---

## Step 1: Initialize the Go Module & Repo

* Initialize the Go module:
  ```bash
  go mod init <module-name>
  ```
* Create the standard directory structure:
  ```text
  ├── cmd/
  │   └── server/
  ├── internal/
  │   ├── job/
  │   ├── store/
  │   ├── worker/
  │   └── api/
  ├── go.mod
  └── README.md
  ```

---

## Step 2: `internal/job` — Domain Model

**Responsibility:** Define what a job looks like and its valid states. This package should have zero dependencies on `store`, `worker`, or `api`.

* **What to define:**
  * `Status` type (`string`) and constants:
    * `StatusPending`
    * `StatusProcessing`
    * `StatusCompleted`
    * `StatusFailed`
  * `Job` struct: `ID`, `Payload`, `Status`, `Attempts`, `MaxRetries`, `Error`, `CreatedAt`, `UpdatedAt`.
  * Constructor helper such as `New(id, payload string, maxRetries int) *Job` that initializes `StatusPending` and timestamps.
* **Verification:** `go build ./internal/job` succeeds.

---

## Step 3: `internal/store` — Concurrency-Safe Storage

**Responsibility:** Safely store, read, and update jobs across multiple goroutines without data races.

* **What to define:**
  * A `Store` interface (or concrete `MemoryStore` struct) with:
    * `Save(j *job.Job) error`
    * `Get(id string) (*job.Job, error)`
    * `Update(id string, fn func(*job.Job)) error`
    * `List() []*job.Job`
  * Inside `MemoryStore`: a `sync.RWMutex` protecting a `map[string]*job.Job`.
  * Return **copies** of `job.Job` on `Get`/`List` so callers reading JSON cannot race with workers mutating fields.
* **Verification:** Write a unit test spawning ~20 goroutines reading and writing concurrently and verify `go test -race ./internal/store` passes.

---

## Step 4: `internal/worker` — Worker Pool & Retry Engine

**Responsibility:** Manage the buffered job channel, spin up worker goroutines, execute work, handle retries, and wait for workers on shutdown.

* **What to define:**
  * `HandlerFunc` type (e.g., `type HandlerFunc func(ctx context.Context, j *job.Job) error`) so the pool is decoupled from what the job actually does.
  * `Pool` struct holding:
    * `jobs chan string` (buffered channel of job IDs)
    * `store` reference
    * `handler` function
    * `workerCount int`
    * `wg sync.WaitGroup`
  * Key methods:
    * `NewPool(...) *Pool`
    * `Start(ctx context.Context)` — launches `workerCount` goroutines.
    * `Submit(jobID string) error` — sends job ID to channel (handle full queue / closed state cleanly).
    * `Shutdown()` — closes the `jobs` channel and calls `wg.Wait()`.
  * Inside each worker goroutine:
    * `defer p.wg.Done()`
    * Pull job ID from channel -> mark `Processing` -> run `handler` -> if error and `Attempts < MaxRetries`, wait a short backoff (respecting `ctx.Done()`) and retry -> otherwise mark `Completed` or `Failed`.
* **Verification:** Submit a few test jobs (including one designed to fail) in a unit test, call `Shutdown()`, and verify with `go test -race ./internal/worker` that all jobs reach `Completed` or `Failed`.

---

## Step 5: `internal/api` — REST API Handlers

**Responsibility:** Expose HTTP endpoints to submit jobs and inspect their status. It should only talk to `store` and `worker.Pool`—never touch goroutines or mutexes directly.

* **What to define:**
  * `Handler` struct holding `store` and `pool`.
  * Routes (using `http.NewServeMux()`):
    * `POST /jobs` — validate JSON body, create `job.New(...)`, save to `store`, call `pool.Submit(j.ID)`, return `202 Accepted` with job JSON.
    * `GET /jobs/{id}` — read `id` via `r.PathValue("id")`, fetch from `store`, return `200 OK` or `404 Not Found`.
    * `GET /jobs` — return list of all jobs (`200 OK`).
  * Small JSON response/error helper so every endpoint returns consistent JSON and `Content-Type: application/json`.
* **Verification:** `go build ./internal/api` succeeds and handler tests pass.

---

## Step 6: `cmd/server/main.go` — Wiring & Graceful Shutdown

**Responsibility:** Connect all packages, define a sample job handler, start the server, and orchestrate graceful shutdown.

* **Order of operations:**
  1. Read config (port, worker count, queue size, default max retries—via flags or env vars with sensible defaults).
  2. Initialize `store`, `worker.Pool` (with a simulated job function that sleeps briefly and occasionally fails for testing retries), and `api.Handler`.
  3. Create a signal-aware context (`signal.NotifyContext`).
  4. Start `pool.Start(ctx)`.
  5. Start `http.Server` in a goroutine.
  6. Block on `<-ctx.Done()`.
  7. On signal: call `srv.Shutdown(timeoutCtx)` first (stop accepting new requests), then `pool.Shutdown()` (drain & finish active jobs), then exit cleanly.

---

## Step 7: `README.md` & Final Verification

* Document:
  * Architecture overview & folder structure
  * How to run (`go run -race ./cmd/server`)
  * `curl` examples for `POST /jobs`, `GET /jobs/{id}`, and `GET /jobs`
  * How retries and graceful shutdown work
* Verify end-to-end with `-race` enabled while submitting concurrent requests and pressing `Ctrl+C`.

