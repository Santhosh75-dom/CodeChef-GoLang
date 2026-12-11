package worker

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/Santhosh75-dom/CodeChef-GoLang/internal/job"
)

var (
	ErrQueueFull  = errors.New("job queue is full")
	ErrPoolClosed = errors.New("worker pool is closed")
)

// HandlerFunc executes a job's work and returns an output map or an error.
type HandlerFunc func(ctx context.Context, j *job.Job) (map[string]string, error)

// Pool manages a fixed set of worker goroutines consuming job IDs from a buffered channel.
type Pool struct {
	jobs        chan string
	store       job.Storage
	handler     HandlerFunc
	workerCount int
	retryDelay  time.Duration
	wg          sync.WaitGroup
	mu          sync.Mutex
	closed      bool
}

// NewPool creates a worker pool with the given concurrency, queue capacity, and retry delay.
func NewPool(store job.Storage, handler HandlerFunc, workerCount, queueSize int, retryDelay time.Duration) *Pool {
	if workerCount <= 0 {
		workerCount = 1
	}
	if queueSize <= 0 {
		queueSize = 16
	}
	if retryDelay < 0 {
		retryDelay = 0
	}

	return &Pool{
		jobs:        make(chan string, queueSize),
		store:       store,
		handler:     handler,
		workerCount: workerCount,
		retryDelay:  retryDelay,
	}
}

// Start launches the worker goroutines.
func (p *Pool) Start(ctx context.Context) {
	for i := 1; i <= p.workerCount; i++ {
		p.wg.Add(1)
		go p.runWorker(ctx, i)
	}
}

// Submit enqueues a job ID without blocking if the queue is full.
func (p *Pool) Submit(jobID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return ErrPoolClosed
	}

	select {
	case p.jobs <- jobID:
		return nil
	default:
		return ErrQueueFull
	}
}

// Shutdown stops accepting new jobs, closes the queue, and waits for all workers to finish.
func (p *Pool) Shutdown() {
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		close(p.jobs)
	}
	p.mu.Unlock()

	p.wg.Wait()
}

func (p *Pool) runWorker(ctx context.Context, workerID int) {
	defer p.wg.Done()
	log.Printf("[worker-%d] started", workerID)

	for jobID := range p.jobs {
		p.processJob(ctx, workerID, jobID)
	}

	log.Printf("[worker-%d] stopped", workerID)
}

func (p *Pool) processJob(ctx context.Context, workerID int, jobID string) {
	// Keep status persistence working even if ctx is cancelled during shutdown.
	persistCtx := context.WithoutCancel(ctx)

	j, err := p.store.Get(persistCtx, jobID)
	if err != nil {
		log.Printf("[worker-%d] failed to load job %s: %v", workerID, jobID, err)
		return
	}

	now := time.Now().UTC()
	j.Status = job.StatusProcessing
	j.StartedAt = &now
	if err := p.store.Update(persistCtx, j); err != nil {
		log.Printf("[worker-%d] failed to mark job %s processing: %v", workerID, jobID, err)
		return
	}

	for {
		output, err := p.handler(ctx, j)
		if err == nil {
			doneAt := time.Now().UTC()
			j.Status = job.StatusCompleted
			j.Output = output
			j.Error = ""
			j.CompletedAt = &doneAt
			if updateErr := p.store.Update(persistCtx, j); updateErr != nil {
				log.Printf("[worker-%d] failed to mark job %s completed: %v", workerID, jobID, updateErr)
			}
			return
		}

		j.Error = err.Error()
		if j.Retries >= j.MaxRetries {
			doneAt := time.Now().UTC()
			j.Status = job.StatusFailed
			j.CompletedAt = &doneAt
			if updateErr := p.store.Update(persistCtx, j); updateErr != nil {
				log.Printf("[worker-%d] failed to mark job %s failed: %v", workerID, jobID, updateErr)
			}
			return
		}

		j.Retries++
		if updateErr := p.store.Update(persistCtx, j); updateErr != nil {
			log.Printf("[worker-%d] failed to update retry count for job %s: %v", workerID, jobID, updateErr)
		}
		log.Printf("[worker-%d] job %s failed (%v); retrying (%d/%d)", workerID, jobID, err, j.Retries, j.MaxRetries)

		if p.retryDelay > 0 {
			timer := time.NewTimer(p.retryDelay)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				doneAt := time.Now().UTC()
				j.Status = job.StatusFailed
				j.Error = ctx.Err().Error()
				j.CompletedAt = &doneAt
				_ = p.store.Update(persistCtx, j)
				return
			}
		}
	}
}
