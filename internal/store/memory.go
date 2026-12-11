package store

import (
	"context"
	"errors"
	"maps"
	"sync"
	"time"

	"github.com/Santhosh75-dom/CodeChef-GoLang/internal/job"
)

var (
	ErrNotFound      = errors.New("job not found")
	ErrAlreadyExists = errors.New("job already exists")
	ErrInvalidJob    = errors.New("invalid job")
)

// MemoryStore is a concurrency-safe in-memory implementation of job.Storage.
type MemoryStore struct {
	mu   sync.RWMutex
	jobs map[string]*job.Job
}

// Compile-time check that *MemoryStore implements job.Storage.
var _ job.Storage = (*MemoryStore)(nil)

// NewMemoryStore initializes and returns a new MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		jobs: make(map[string]*job.Job),
	}
}

// Put stores a new job. It returns ErrAlreadyExists if a job with the same ID exists.
func (s *MemoryStore) Put(ctx context.Context, j *job.Job) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if j == nil || j.ID == "" {
		return ErrInvalidJob
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.jobs[j.ID]; exists {
		return ErrAlreadyExists
	}

	s.jobs[j.ID] = cloneJob(j)
	return nil
}

// Get returns a copy of the job with the given ID, or ErrNotFound if missing.
func (s *MemoryStore) Get(ctx context.Context, id string) (*job.Job, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	j, exists := s.jobs[id]
	if !exists {
		return nil, ErrNotFound
	}

	return cloneJob(j), nil
}

// Update replaces an existing job's state in the store.
func (s *MemoryStore) Update(ctx context.Context, j *job.Job) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if j == nil || j.ID == "" {
		return ErrInvalidJob
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.jobs[j.ID]; !exists {
		return ErrNotFound
	}

	updated := cloneJob(j)
	updated.UpdatedAt = time.Now().UTC()
	s.jobs[j.ID] = updated
	return nil
}

// List returns copies of stored jobs, capped at limit if limit > 0.
func (s *MemoryStore) List(ctx context.Context, limit int) ([]job.Job, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]job.Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		result = append(result, *cloneJob(j))
		if limit > 0 && len(result) >= limit {
			break
		}
	}
	return result, nil
}

func cloneJob(j *job.Job) *job.Job {
	if j == nil {
		return nil
	}
	cp := *j
	cp.Input = maps.Clone(j.Input)
	cp.Output = maps.Clone(j.Output)
	cp.StartedAt = cloneTimePtr(j.StartedAt)
	cp.CompletedAt = cloneTimePtr(j.CompletedAt)
	return &cp
}

func cloneTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	cp := *t
	return &cp
}

