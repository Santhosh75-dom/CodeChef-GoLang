package job

import (
	"context"
	"time"
)

type Status string

const (
	StatusPending    Status = "PENDING"
	StatusProcessing Status = "PROCESSING"
	StatusCompleted  Status = "COMPLETED"
	StatusFailed     Status = "FAILED"
)

type Job struct {
	ID          string            `json:"id"`
	Input       map[string]string `json:"input"`
	Status      Status            `json:"status"`
	Output      map[string]string `json:"output,omitempty"`
	Error       string            `json:"error,omitempty"`
	Retries     int               `json:"retries"`
	MaxRetries  int               `json:"max_retries"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
	StartedAt   *time.Time        `json:"started_at,omitempty"`
	CompletedAt *time.Time        `json:"completed_at,omitempty"`
}

func New(id string, input map[string]string, maxRetries int) *Job {
	now := time.Now().UTC()
	return &Job{
		ID:         id,
		Input:      input,
		Status:     StatusPending,
		MaxRetries: maxRetries,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}

type Storage interface {
	Put(ctx context.Context, job *Job) error
	Get(ctx context.Context, id string) (*Job, error)
	Update(ctx context.Context, job *Job) error
	List(ctx context.Context, limit int) ([]Job, error)
}
