# Concurrent Job Processing System — Progress Tracker

Use this checklist to track your progress as you build each module.

---

## Step 0: Setup & Repo
- [x] Create implementation plan ([IMPLEMENTATION_PLAN.md](./IMPLEMENTATION_PLAN.md))
- [x] Initialize local Git repository (`main`) and link to `origin` (`Santhosh75-dom/CodeChef-GoLang`)
- [ ] Run `go mod init <module-name>`
- [ ] Create folder structure (`cmd/server`, `internal/job`, `internal/store`, `internal/worker`, `internal/api`)
- [ ] Push initial commit to GitHub

---

## Step 1: `internal/job` — Domain Model
- [ ] Define `Status` type and constants (`Pending`, `Processing`, `Completed`, `Failed`)
- [ ] Define `Job` struct (`ID`, `Payload`, `Status`, `Attempts`, `MaxRetries`, `Error`, `CreatedAt`, `UpdatedAt`)
- [ ] Add `New(...)` constructor helper
- [ ] **Verify:** `go build ./internal/job` passes

---

## Step 2: `internal/store` — Concurrency-Safe Storage
- [ ] Define `MemoryStore` with `sync.RWMutex` and `map[string]*job.Job`
- [ ] Implement `Save`, `Get` (return copy), `Update`, and `List` (return copies)
- [ ] Write concurrent read/write unit tests
- [ ] **Verify:** `go test -race ./internal/store` passes

---

## Step 3: `internal/worker` — Worker Pool & Retry Engine
- [ ] Define `HandlerFunc` type
- [ ] Define `Pool` struct (`jobs chan string`, `store`, `handler`, `workerCount`, `sync.WaitGroup`)
- [ ] Implement `NewPool`, `Start(ctx)`, `Submit(jobID)`, and `Shutdown()`
- [ ] Implement worker loop with status updates (`Processing` -> `Completed` / `Failed`) and retry backoff
- [ ] Write unit tests (normal execution + failure/retry + shutdown)
- [ ] **Verify:** `go test -race ./internal/worker` passes

---

## Step 4: `internal/api` — REST API Handlers
- [ ] Define `Handler` struct holding `store` and `pool`
- [ ] Implement `POST /jobs` (returns `202 Accepted`)
- [ ] Implement `GET /jobs/{id}` (returns `200 OK` or `404 Not Found`)
- [ ] Implement `GET /jobs` (returns `200 OK`)
- [ ] Add JSON response & error helpers
- [ ] **Verify:** `go build ./internal/api` and handler tests pass

---

## Step 5: `cmd/server/main.go` — Wiring & Graceful Shutdown
- [ ] Load config (port, worker count, queue size, max retries)
- [ ] Wire `store`, `worker.Pool` (with sample job handler), and `api.Handler`
- [ ] Set up `signal.NotifyContext` for `SIGINT` / `SIGTERM`
- [ ] Start `pool.Start(ctx)` and `http.Server`
- [ ] Implement graceful shutdown order: `srv.Shutdown` -> `pool.Shutdown`
- [ ] **Verify:** `go run -race ./cmd/server` handles concurrent requests and `Ctrl+C` cleanly

---

## Step 6: `README.md` & Final Submission
- [ ] Write `README.md` (architecture, folder structure, setup, `curl` examples, design notes)
- [ ] Run `go test -race ./...` across the entire repo
- [ ] Commit and push final code to GitHub before **Sunday, 13 Dec, 6:00 PM**

