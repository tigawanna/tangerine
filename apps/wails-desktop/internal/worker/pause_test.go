package worker

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A paused queue holds a job back instead of running it; Resume runs it at
// once, without waiting out the rest of the pause.
func TestPauseHoldsJobsAndResumeRunsThem(t *testing.T) {
	s := NewJobQueueService(filepath.Join(t.TempDir(), "jobs.db"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	ran := make(chan struct{}, 1)
	RegisterJobHandler(s, "probe", func(context.Context, QueuedJob) error {
		ran <- struct{}{}
		return nil
	})
	if err := s.ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	defer s.ServiceShutdown()

	s.Pause(30)
	if stats, err := s.Activity(); err != nil || stats.PausedUntil == 0 {
		t.Fatalf("activity while paused = %+v, %v; want PausedUntil set", stats, err)
	}
	if err := Enqueue(t.Context(), s, "probe", "x"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ran:
		t.Fatal("a job ran while paused")
	case <-time.After(1500 * time.Millisecond):
	}

	s.Resume()
	select {
	case <-ran:
	case <-time.After(10 * time.Second):
		t.Fatal("resume did not run the held job")
	}
}

// Stop all clears the backlog.
func TestStopAllClearsWaitingJobs(t *testing.T) {
	s := NewJobQueueService(filepath.Join(t.TempDir(), "jobs.db"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	RegisterJobHandler(s, "probe", func(context.Context, QueuedJob) error { return nil })
	if err := s.ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	defer s.ServiceShutdown()
	for range 3 {
		if err := Enqueue(t.Context(), s, "probe", "x", Delay(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	stopped, err := s.StopAll()
	if err != nil || stopped != 3 {
		t.Fatalf("StopAll = %d, %v; want 3", stopped, err)
	}
	stats, err := s.Activity()
	if err != nil || stats.Waiting+stats.Delayed != 0 {
		t.Fatalf("after StopAll = %+v, %v; want an empty backlog", stats, err)
	}
}
