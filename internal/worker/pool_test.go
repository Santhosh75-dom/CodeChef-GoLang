package worker

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Santhosh75-dom/CodeChef-GoLang/internal/job"
	"github.com/Santhosh75-dom/CodeChef-GoLang/internal/store"
)

func TestPool_Success(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()

	handler := func(ctx context.Context, j *job.Job) (map[string]string, error) {
		return map[string]string{"echo": j.Input["msg"]}, nil
	}

	pool := NewPool(st, handler, 3, 10, 5*time.Millisecond)
	pool.Start(ctx)

	const totalJobs = 6
	for i := range totalJobs {
		id := fmt.Sprintf("job-%d", i)
		j := job.New(id, map[string]string{"msg": id}, 1)
		if err := st.Put(ctx, j); err != nil {
			t.Fatalf("Put(%s) failed: %v", id, err)
		}
		if err := pool.Submit(id); err != nil {
			t.Fatalf("Submit(%s) failed: %v", id, err)
		}
	}

	pool.Shutdown()

	for i := range totalJobs {
		id := fmt.Sprintf("job-%d", i)
		got, err := st.Get(ctx, id)
		if err != nil {
			t.Fatalf("Get(%s) failed: %v", id, err)
		}
		if got.Status != job.StatusCompleted {
			t.Fatalf("job %s status = %s, want %s", id, got.Status, job.StatusCompleted)
		}
		if got.Output["echo"] != id {
			t.Fatalf("job %s output = %v, want echo=%s", id, got.Output, id)
		}
	}
}

func TestPool_RetryAndFail(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()

	var flakyAttempts atomic.Int32
	handler := func(ctx context.Context, j *job.Job) (map[string]string, error) {
		switch j.ID {
		case "flaky":
			if flakyAttempts.Add(1) == 1 {
				return nil, errors.New("temporary error")
			}
			return map[string]string{"result": "ok"}, nil
		case "always-fail":
			return nil, errors.New("permanent error")
		default:
			return nil, nil
		}
	}

	pool := NewPool(st, handler, 2, 10, 5*time.Millisecond)
	pool.Start(ctx)

	flakyJob := job.New("flaky", map[string]string{"type": "flaky"}, 2)
	failJob := job.New("always-fail", map[string]string{"type": "fail"}, 2)

	if err := st.Put(ctx, flakyJob); err != nil {
		t.Fatalf("Put(flaky) failed: %v", err)
	}
	if err := st.Put(ctx, failJob); err != nil {
		t.Fatalf("Put(always-fail) failed: %v", err)
	}

	if err := pool.Submit(flakyJob.ID); err != nil {
		t.Fatalf("Submit(flaky) failed: %v", err)
	}
	if err := pool.Submit(failJob.ID); err != nil {
		t.Fatalf("Submit(always-fail) failed: %v", err)
	}

	pool.Shutdown()

	gotFlaky, err := st.Get(ctx, "flaky")
	if err != nil {
		t.Fatalf("Get(flaky) failed: %v", err)
	}
	if gotFlaky.Status != job.StatusCompleted || gotFlaky.Retries != 1 {
		t.Fatalf("flaky job = %+v, want COMPLETED with 1 retry", gotFlaky)
	}

	gotFail, err := st.Get(ctx, "always-fail")
	if err != nil {
		t.Fatalf("Get(always-fail) failed: %v", err)
	}
	if gotFail.Status != job.StatusFailed || gotFail.Retries != 2 || gotFail.Error == "" {
		t.Fatalf("always-fail job = %+v, want FAILED with 2 retries and error", gotFail)
	}
}

func TestPool_QueueFullAndShutdown(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()

	started := make(chan struct{})
	release := make(chan struct{})

	handler := func(ctx context.Context, j *job.Job) (map[string]string, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		return nil, nil
	}

	// 1 worker, queue size 1: 1 job runs in worker, 1 sits in queue, 3rd hits ErrQueueFull.
	pool := NewPool(st, handler, 1, 1, 0)
	pool.Start(ctx)

	for _, id := range []string{"j1", "j2", "j3"} {
		if err := st.Put(ctx, job.New(id, nil, 0)); err != nil {
			t.Fatalf("Put(%s) failed: %v", id, err)
		}
	}

	if err := pool.Submit("j1"); err != nil {
		t.Fatalf("Submit(j1) failed: %v", err)
	}
	<-started // Wait until j1 is picked up by the single worker.

	if err := pool.Submit("j2"); err != nil {
		t.Fatalf("Submit(j2) failed: %v", err)
	}
	if err := pool.Submit("j3"); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("Submit(j3) error = %v, want ErrQueueFull", err)
	}

	close(release)
	pool.Shutdown()

	if err := pool.Submit("j3"); !errors.Is(err, ErrPoolClosed) {
		t.Fatalf("Submit after Shutdown error = %v, want ErrPoolClosed", err)
	}
}

