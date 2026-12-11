# Concurrent Job Processing System — Progress Tracker

Use this checklist to track your progress as you build each module.

---

## Step 0: Setup & Repo
- [x] Create implementation plan ([IMPLEMENTATION_PLAN.md](./IMPLEMENTATION_PLAN.md))
- [x] Initialize local Git repository (`main`) and link to `origin` (`Santhosh75-dom/CodeChef-GoLang`)
- [x] Run `go mod init <module-name>`
- [x] Create folder structure (`cmd/server`, `internal/job`, `internal/store`, `internal/worker`, `internal/api`)
- [x] Push initial commit to GitHub

---

## Step 1: `internal/job` — Domain Model
- [x] Define `Status` type and constants (`Pending`, `Processing`, `Completed`, `Failed`)
- [x] Define `Job` struct (`ID`, `Payload`, `Status`, `Attempts`, `MaxRetries`, `Error`, `CreatedAt`, `UpdatedAt`)
- [x] Add `New(...)` constructor helper
- [x] **Verify:** `go build ./internal/job` passes

---

## Step 2: `internal/store` — Concurrency-Safe Storage
- [x] Define `MemoryStore` with `sync.RWMutex` and `map[string]*job.Job`
- [x] Implement `Save`, `Get` (return copy), `Update`, and `List` (return copies)
- [x] Write concurrent read/write unit tests
- [x] **Verify:** `go test -race ./internal/store` passes

---

## Step 3: `internal/worker` — Worker Pool & Retry Engine
- [x] Define `HandlerFunc` type
- [x] Define `Pool` struct (`jobs chan string`, `store`, `handler`, `workerCount`, `sync.WaitGroup`)
- [x] Implement `NewPool`, `Start(ctx)`, `Submit(jobID)`, and `Shutdown()`
- [x] Implement worker loop with status updates (`Processing` -> `Completed` / `Failed`) and retry backoff
- [x] Write unit tests (normal execution + failure/retry + shutdown)
- [x] **Verify:** `go test -race ./internal/worker` passes

---

## Step 4: `internal/api` — REST API Handlers
- [x] Define `Handler` struct holding `store` and `pool`
- [x] Implement `POST /jobs` (returns `202 Accepted`)
- [x] Implement `GET /jobs/{id}` (returns `200 OK` or `404 Not Found`)
- [x] Implement `GET /jobs` (returns `200 OK`)
- [x] Add JSON response & error helpers
- [x] **Verify:** `go build ./internal/api` and handler tests pass

---

## Step 5: `cmd/server/main.go` — Wiring & Graceful Shutdown
- [x] Load config (port, worker count, queue size, max retries)
- [x] Wire `store`, `worker.Pool` (with sample job handler), and `api.Handler`
- [x] Set up `signal.NotifyContext` for `SIGINT` / `SIGTERM`
- [x] Start `pool.Start(ctx)` and `http.Server`
- [x] Implement graceful shutdown order: `srv.Shutdown` -> `pool.Shutdown`
- [x] **Verify:** `go run -race ./cmd/server` handles concurrent requests and `Ctrl+C` cleanly

---

## Step 6: `README.md` & Final Submission
- [x] Write `README.md` (architecture, folder structure, setup, `curl` examples, design notes)
- [x] Run `go test -race ./...` across the entire repo
- [x] Commit and push final code to GitHub before **Sunday, 13 Dec, 6:00 PM**

