package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Santhosh75-dom/CodeChef-GoLang/internal/api"
	"github.com/Santhosh75-dom/CodeChef-GoLang/internal/job"
	"github.com/Santhosh75-dom/CodeChef-GoLang/internal/store"
	"github.com/Santhosh75-dom/CodeChef-GoLang/internal/worker"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP server listen address")
	workerCount := flag.Int("workers", 4, "number of concurrent worker goroutines")
	queueSize := flag.Int("queue", 20, "buffered job queue capacity")
	maxRetries := flag.Int("retries", 3, "default max retries per job")
	retryDelay := flag.Duration("retry-delay", 500*time.Millisecond, "delay between retries")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st := store.NewMemoryStore()
	pool := worker.NewPool(st, sampleHandler, *workerCount, *queueSize, *retryDelay)
	pool.Start(ctx)

	handler := api.NewHandler(st, pool, *maxRetries)
	srv := &http.Server{
		Addr:              *addr,
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("server listening on %s (workers=%d, queue=%d)", *addr, *workerCount, *queueSize)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		log.Println("shutdown signal received; draining requests and active jobs...")
	case err := <-errCh:
		if err != nil {
			log.Printf("server error: %v", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP server shutdown error: %v", err)
	}

	pool.Shutdown()
	log.Println("graceful shutdown complete")
}

func sampleHandler(ctx context.Context, j *job.Job) (map[string]string, error) {
	// Simulate work while respecting shutdown cancellation.
	timer := time.NewTimer(1 * time.Second)
	defer timer.Stop()

	select {
	case <-timer.C:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	if j.Input["fail"] == "true" {
		return nil, fmt.Errorf("simulated failure for job %s", j.ID)
	}
	if j.Input["flaky"] == "true" && j.Retries == 0 {
		return nil, fmt.Errorf("transient failure on first attempt for job %s", j.ID)
	}

	return map[string]string{
		"message": "job completed successfully",
		"task":    j.Input["task"],
	}, nil
}

