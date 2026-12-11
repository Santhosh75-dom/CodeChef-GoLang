package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Santhosh75-dom/CodeChef-GoLang/internal/job"
	"github.com/Santhosh75-dom/CodeChef-GoLang/internal/store"
	"github.com/Santhosh75-dom/CodeChef-GoLang/internal/worker"
)

// Handler exposes HTTP endpoints for submitting and inspecting jobs.
type Handler struct {
	store             job.Storage
	pool              *worker.Pool
	defaultMaxRetries int
}

// NewHandler creates a new API Handler.
func NewHandler(st job.Storage, pool *worker.Pool, defaultMaxRetries int) *Handler {
	if defaultMaxRetries < 0 {
		defaultMaxRetries = 0
	}
	return &Handler{
		store:             st,
		pool:              pool,
		defaultMaxRetries: defaultMaxRetries,
	}
}

// Routes registers the REST API routes on a ServeMux.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /jobs", h.submitJob)
	mux.HandleFunc("GET /jobs", h.listJobs)
	mux.HandleFunc("GET /jobs/{id}", h.getJob)
	return mux
}

type submitJobRequest struct {
	Input      map[string]string `json:"input"`
	MaxRetries *int              `json:"max_retries,omitempty"`
}

func (h *Handler) submitJob(w http.ResponseWriter, r *http.Request) {
	var req submitJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	if len(req.Input) == 0 {
		writeError(w, http.StatusBadRequest, "input map is required and cannot be empty")
		return
	}

	maxRetries := h.defaultMaxRetries
	if req.MaxRetries != nil {
		if *req.MaxRetries < 0 {
			writeError(w, http.StatusBadRequest, "max_retries cannot be negative")
			return
		}
		maxRetries = *req.MaxRetries
	}

	id, err := newJobID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate job ID")
		return
	}

	j := job.New(id, req.Input, maxRetries)
	if err := h.store.Put(r.Context(), j); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save job")
		return
	}

	if err := h.pool.Submit(j.ID); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, worker.ErrQueueFull) || errors.Is(err, worker.ErrPoolClosed) {
			status = http.StatusServiceUnavailable
		}
		j.Status = job.StatusFailed
		j.Error = err.Error()
		_ = h.store.Update(r.Context(), j)
		writeError(w, status, err.Error())
		return
	}

	writeJSON(w, http.StatusAccepted, j)
}

func (h *Handler) getJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	j, err := h.store.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "job not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to fetch job")
		return
	}

	writeJSON(w, http.StatusOK, j)
}

func (h *Handler) listJobs(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			writeError(w, http.StatusBadRequest, "invalid limit query parameter")
			return
		}
		limit = parsed
	}

	jobs, err := h.store.List(r.Context(), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list jobs")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"jobs":  jobs,
		"count": len(jobs),
	})
}

func newJobID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

