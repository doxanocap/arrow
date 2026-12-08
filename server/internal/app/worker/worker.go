package worker

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
)

const jobTimeout = 60 * time.Second

type Job interface {
	Name() string
	Run(ctx context.Context) error
}

type Worker struct {
	interval time.Duration
	jobs     []Job
	wg       sync.WaitGroup
	lastErr  atomic.Pointer[dto.JobError]
}

func NewWorker(interval time.Duration, jobs ...Job) *Worker {
	return &Worker{interval: interval, jobs: jobs}
}

func (w *Worker) Serve(ctx context.Context) {
	for _, job := range w.jobs {
		w.wg.Add(1)
		go func(job Job) {
			defer w.wg.Done()
			w.run(ctx, job)
		}(job)
	}
}

// LastError returns the latest failed job run until that job succeeds again.
func (w *Worker) LastError() *dto.JobError { return w.lastErr.Load() }

func (w *Worker) WaitShutdown() {
	w.wg.Wait()
}

// wakeable is a job that may run before its next tick.
type wakeable interface {
	Wakeup() <-chan struct{}
}

func (w *Worker) run(ctx context.Context, job Job) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	// A nil channel never fires, so other jobs keep the ticker only.
	var wakeup <-chan struct{}
	if j, ok := job.(wakeable); ok {
		wakeup = j.Wakeup()
	}

	for {
		if err := runJob(ctx, job); err != nil {
			slog.ErrorContext(ctx, "worker job failed", "job", job.Name(), "error", err)
			w.lastErr.Store(&dto.JobError{Job: job.Name(), Error: err.Error(), At: time.Now().UTC()})
		} else if last := w.lastErr.Load(); last != nil && last.Job == job.Name() {
			// A successful run of the same job clears its error.
			w.lastErr.CompareAndSwap(last, nil)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-wakeup:
		}
	}
}

func runJob(ctx context.Context, job Job) (err error) {
	defer func() {
		if recover() != nil {
			err = errtrace.New("worker job panicked")
		}
	}()

	jobCtx, cancel := context.WithTimeout(ctx, jobTimeout)
	defer cancel()

	return job.Run(jobCtx)
}
