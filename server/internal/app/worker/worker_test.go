package worker

import (
	"context"
	"testing"
	"time"
)

type countingJob struct {
	runs   chan struct{}
	wakeup chan struct{}
}

func (j *countingJob) Name() string              { return "counting" }
func (j *countingJob) Wakeup() <-chan struct{}   { return j.wakeup }
func (j *countingJob) Run(context.Context) error { j.runs <- struct{}{}; return nil }

func TestWorkerRunsOnWakeup(t *testing.T) {
	job := &countingJob{runs: make(chan struct{}, 10), wakeup: make(chan struct{}, 1)}
	w := NewWorker(time.Hour, job)
	ctx, cancel := context.WithCancel(t.Context())
	w.Serve(ctx)
	t.Cleanup(func() { cancel(); w.WaitShutdown() })
	<-job.runs // the first run starts immediately

	job.wakeup <- struct{}{}

	select {
	case <-job.runs:
	case <-time.After(time.Second):
		t.Fatal("job did not run on wakeup before its hourly tick")
	}
}
