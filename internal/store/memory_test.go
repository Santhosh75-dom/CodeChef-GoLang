package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/Santhosh75-dom/CodeChef-GoLang/internal/job"
)

func TestMemoryStore_CRUD(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	j := job.New("job-1", map[string]string{"task": "email"}, 3)
	if err := s.Put(ctx, j); err != nil {
		t.Fatalf("Put failed: %v", err)
	}

	// Duplicate Put should return ErrAlreadyExists.
	if err := s.Put(ctx, j); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("expected ErrAlreadyExists, got %v", err)
	}

	// Missing Get should return ErrNotFound.
	if _, err := s.Get(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	got, err := s.Get(ctx, "job-1")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if got.ID != "job-1" || got.Status != job.StatusPending {
		t.Fatalf("unexpected job: %+v", got)
	}

	// Mutating the returned copy must not affect stored state.
	got.Input["task"] = "mutated"
	again, err := s.Get(ctx, "job-1")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if again.Input["task"] != "email" {
		t.Fatalf("stored map was mutated: got %q, want %q", again.Input["task"], "email")
	}

	// Update and List.
	again.Status = job.StatusProcessing
	if err := s.Update(ctx, again); err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	updated, err := s.Get(ctx, "job-1")
	if err != nil {
		t.Fatalf("Get after Update failed: %v", err)
	}
	if updated.Status != job.StatusProcessing {
		t.Fatalf("expected status %s, got %s", job.StatusProcessing, updated.Status)
	}

	list, err := s.List(ctx, 10)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 job in list, got %d", len(list))
	}
}

func TestMemoryStore_Concurrency(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	const workers = 20
	var wg sync.WaitGroup

	// Concurrent writers: Put + Update.
	for i := range workers {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			jobID := fmt.Sprintf("job-%d", id)
			j := job.New(jobID, map[string]string{"index": fmt.Sprintf("%d", id)}, 2)

			if err := s.Put(ctx, j); err != nil {
				t.Errorf("Put(%s) failed: %v", jobID, err)
				return
			}

			j.Status = job.StatusCompleted
			if err := s.Update(ctx, j); err != nil {
				t.Errorf("Update(%s) failed: %v", jobID, err)
			}
		}(i)
	}

	// Concurrent readers: Get + List.
	for i := range workers {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			jobID := fmt.Sprintf("job-%d", id)

			if _, err := s.Get(ctx, jobID); err != nil && !errors.Is(err, ErrNotFound) {
				t.Errorf("Get(%s) unexpected error: %v", jobID, err)
			}
			if _, err := s.List(ctx, 0); err != nil {
				t.Errorf("List failed: %v", err)
			}
		}(i)
	}

	wg.Wait()

	all, err := s.List(ctx, 0)
	if err != nil {
		t.Fatalf("final List failed: %v", err)
	}
	if len(all) != workers {
		t.Fatalf("expected %d jobs, got %d", workers, len(all))
	}
}

