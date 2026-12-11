# Concurrent Job Processing System (Go)

A concurrent background job-processing system built in Go using **goroutines**, **buffered channels**, **sync.RWMutex**, **sync.WaitGroup**, **context-based graceful shutdown**, and a **REST API**.

---

## Features

- **Worker Pool (`goroutines` + `channels`)**: Fixed number of concurrent workers consuming job IDs from a bounded buffered queue.
- **Job Lifecycle Tracking**: Tracks `PENDING`, `PROCESSING`, `COMPLETED`, and `FAILED` states with timestamps (`created_at`, `started_at`, `completed_at`, `updated_at`).
- **Retry Mechanism**: Automatically retries failed jobs up to `max_retries` with a configurable delay before marking them `FAILED`.
- **Concurrency Safety (`sync.RWMutex`)**: Thread-safe in-memory store with deep cloning on reads/writes to prevent data races.
- **Graceful Shutdown (`context.Context` + `sync.WaitGroup`)**: Listens for `SIGINT`/`SIGTERM`, stops accepting new HTTP requests, closes the job queue, and waits for active/queued jobs to finish.
- **REST API (`net/http`)**: Submit jobs (`POST /jobs`), check a job's status (`GET /jobs/{id}`), and list jobs (`GET /jobs`).

---

## Project Structure

```text
├── cmd/
│   └── server/
│       └── main.go          # Entry point, flags, sample handler, graceful shutdown
├── internal/
│   ├── job/
│   │   └── model.go         # Job struct, Status enum, and Storage interface
│   ├── store/
│   │   ├── memory.go        # Thread-safe in-memory Storage implementation
│   │   └── memory_test.go   # CRUD and concurrent read/write tests
│   ├── worker/
│   │   ├── pool.go          # Worker pool, buffered channel, retries, WaitGroup
│   │   └── pool_test.go     # Success, retry/fail, queue-full, and shutdown tests
│   └── api/
│       ├── handler.go       # REST API handlers (POST /jobs, GET /jobs, GET /jobs/{id})
│       └── handler_test.go  # HTTP handler and backpressure (503) tests
├── go.mod
└── README.md
```

---

## Running the Server

```powershell
go run -race ./cmd/server
```

### Optional Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-addr` | `:8080` | HTTP listen address |
| `-workers` | `4` | Number of concurrent worker goroutines |
| `-queue` | `20` | Buffered job queue capacity |
| `-retries` | `3` | Default max retries per job |
| `-retry-delay` | `500ms` | Delay between retry attempts |

Example with custom settings:
```powershell
go run -race ./cmd/server -addr :8080 -workers 3 -queue 10 -retries 2 -retry-delay 300ms
```

---

## API Usage

### 1. Submit a Job (`POST /jobs`)
Returns `202 Accepted` with the created job (`PENDING`).

**PowerShell:**
```powershell
Invoke-RestMethod -Method Post -Uri http://localhost:8080/jobs `
  -ContentType "application/json" `
  -Body '{"input":{"task":"send-email"}}'
```

**curl:**
```bash
curl -X POST http://localhost:8080/jobs \
  -H "Content-Type: application/json" \
  -d '{"input":{"task":"send-email"}}'
```

#### Testing Retries and Failures
The sample handler supports special input flags:
- `"flaky": "true"` — fails on the first attempt, then succeeds on retry.
- `"fail": "true"` — fails every attempt until `max_retries` is exhausted (`FAILED`).

```bash
curl -X POST http://localhost:8080/jobs \
  -H "Content-Type: application/json" \
  -d '{"input":{"task":"sync-data","flaky":"true"},"max_retries":2}'
```

### 2. Check Job Status (`GET /jobs/{id}`)
```bash
curl http://localhost:8080/jobs/<job-id>
```

### 3. List All Jobs (`GET /jobs`)
```bash
curl "http://localhost:8080/jobs?limit=50"
```

---

## Running Tests

Run the entire test suite with Go's race detector enabled:

```powershell
go test -v -race ./...
```
