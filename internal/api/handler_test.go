package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Santhosh75-dom/CodeChef-GoLang/internal/job"
	"github.com/Santhosh75-dom/CodeChef-GoLang/internal/store"
	"github.com/Santhosh75-dom/CodeChef-GoLang/internal/worker"
)

func TestHandler_SubmitAndGetJob(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	pool := worker.NewPool(st, func(ctx context.Context, j *job.Job) (map[string]string, error) {
		return map[string]string{"done": j.Input["task"]}, nil
	}, 2, 10, 5*time.Millisecond)
	pool.Start(ctx)

	routes := NewHandler(st, pool, 3).Routes()

	// 1. POST /jobs -> 202 Accepted
	body := bytes.NewBufferString(`{"input":{"task":"send-email"}}`)
	req := httptest.NewRequest(http.MethodPost, "/jobs", body)
	rec := httptest.NewRecorder()
	routes.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST /jobs status = %d, want %d; body=%s", rec.Code, http.StatusAccepted, rec.Body.String())
	}

	var created job.Job
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if created.ID == "" || created.MaxRetries != 3 {
		t.Fatalf("unexpected created job: %+v", created)
	}

	// Wait for worker pool to finish processing.
	pool.Shutdown()

	// 2. GET /jobs/{id} -> 200 OK (COMPLETED)
	getReq := httptest.NewRequest(http.MethodGet, "/jobs/"+created.ID, nil)
	getRec := httptest.NewRecorder()
	routes.ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("GET /jobs/{id} status = %d, want %d", getRec.Code, http.StatusOK)
	}

	var fetched job.Job
	if err := json.NewDecoder(getRec.Body).Decode(&fetched); err != nil {
		t.Fatalf("failed to decode get response: %v", err)
	}
	if fetched.Status != job.StatusCompleted || fetched.Output["done"] != "send-email" {
		t.Fatalf("unexpected fetched job: %+v", fetched)
	}

	// 3. GET /jobs -> 200 OK with count 1
	listReq := httptest.NewRequest(http.MethodGet, "/jobs", nil)
	listRec := httptest.NewRecorder()
	routes.ServeHTTP(listRec, listReq)

	if listRec.Code != http.StatusOK {
		t.Fatalf("GET /jobs status = %d, want %d", listRec.Code, http.StatusOK)
	}

	var listResp struct {
		Jobs  []job.Job `json:"jobs"`
		Count int       `json:"count"`
	}
	if err := json.NewDecoder(listRec.Body).Decode(&listResp); err != nil {
		t.Fatalf("failed to decode list response: %v", err)
	}
	if listResp.Count != 1 || len(listResp.Jobs) != 1 {
		t.Fatalf("unexpected list response: %+v", listResp)
	}
}

func TestHandler_ValidationAndNotFound(t *testing.T) {
	st := store.NewMemoryStore()
	pool := worker.NewPool(st, nil, 1, 5, 0)
	routes := NewHandler(st, pool, 2).Routes()

	cases := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{"invalid json", http.MethodPost, "/jobs", `{bad`, http.StatusBadRequest},
		{"empty input", http.MethodPost, "/jobs", `{"input":{}}`, http.StatusBadRequest},
		{"negative retries", http.MethodPost, "/jobs", `{"input":{"a":"b"},"max_retries":-1}`, http.StatusBadRequest},
		{"missing job", http.MethodGet, "/jobs/unknown-id", "", http.StatusNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			rec := httptest.NewRecorder()
			routes.ServeHTTP(rec, req)

			if rec.Code != tc.want {
				t.Fatalf("%s status = %d, want %d; body=%s", tc.name, rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestHandler_QueueFullReturns503(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()

	started := make(chan struct{}, 1)
	release := make(chan struct{})

	pool := worker.NewPool(st, func(ctx context.Context, j *job.Job) (map[string]string, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		return nil, nil
	}, 1, 1, 0)
	pool.Start(ctx)
	defer func() {
		close(release)
		pool.Shutdown()
	}()

	routes := NewHandler(st, pool, 0).Routes()

	// 1st job occupies the single worker.
	rec1 := httptest.NewRecorder()
	routes.ServeHTTP(rec1, httptest.NewRequest(http.MethodPost, "/jobs", bytes.NewBufferString(`{"input":{"n":"1"}}`)))
	if rec1.Code != http.StatusAccepted {
		t.Fatalf("1st POST status = %d, want 202", rec1.Code)
	}
	<-started

	// 2nd job fills the buffer (size 1).
	rec2 := httptest.NewRecorder()
	routes.ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/jobs", bytes.NewBufferString(`{"input":{"n":"2"}}`)))
	if rec2.Code != http.StatusAccepted {
		t.Fatalf("2nd POST status = %d, want 202", rec2.Code)
	}

	// 3rd job should be rejected with 503 Service Unavailable.
	rec3 := httptest.NewRecorder()
	routes.ServeHTTP(rec3, httptest.NewRequest(http.MethodPost, "/jobs", bytes.NewBufferString(`{"input":{"n":"3"}}`)))
	if rec3.Code != http.StatusServiceUnavailable {
		t.Fatalf("3rd POST status = %d, want 503; body=%s", rec3.Code, rec3.Body.String())
	}
}

