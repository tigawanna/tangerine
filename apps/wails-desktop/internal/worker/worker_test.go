package worker

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestEnqueueRunsJobHandler(t *testing.T) {
	s := NewJobQueueService(filepath.Join(t.TempDir(), "jobs.db"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	got := make(chan string, 1)
	RegisterJobHandler(s, "echo", func(_ context.Context, job QueuedJob) error {
		var text string
		if err := json.Unmarshal(job.Payload, &text); err != nil {
			return err
		}
		got <- text
		return nil
	})
	if err := s.ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	defer s.ServiceShutdown()

	if err := Enqueue(t.Context(), s, "echo", "hello"); err != nil {
		t.Fatal(err)
	}
	select {
	case text := <-got:
		if text != "hello" {
			t.Fatalf("payload %q", text)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("handler never ran")
	}
}

// The activity view lists delayed jobs, can make one due now, and can cancel
// another so it never runs.
func TestActivityJobsForceRunAndCancel(t *testing.T) {
	s := NewJobQueueService(filepath.Join(t.TempDir(), "jobs.db"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	ran := make(chan string, 1)
	RegisterJobHandler(s, "probe", func(_ context.Context, job QueuedJob) error {
		var name string
		if err := json.Unmarshal(job.Payload, &name); err != nil {
			return err
		}
		ran <- name
		return nil
	})
	if err := s.ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	defer s.ServiceShutdown()

	// Delayed far enough that only our actions can move them.
	if err := Enqueue(t.Context(), s, "probe", "forced", Delay(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := Enqueue(t.Context(), s, "probe", "cancelled", Delay(2*time.Hour)); err != nil {
		t.Fatal(err)
	}

	jobs, err := s.Jobs(10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 2 || jobs[0].State != "delayed" || jobs[1].State != "delayed" {
		t.Fatalf("jobs = %+v, want two delayed", jobs)
	}
	forced, cancelled := jobs[0], jobs[1]

	moved, err := s.ForceRunNow(forced.ID)
	if err != nil || !moved {
		t.Fatalf("ForceRunNow = %v, %v; want true", moved, err)
	}
	select {
	case name := <-ran:
		if name != "forced" {
			t.Fatalf("ran %q, want forced", name)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("forced job never ran")
	}

	removed, err := s.CancelJob(cancelled.ID)
	if err != nil || !removed {
		t.Fatalf("CancelJob = %v, %v; want true", removed, err)
	}
	jobs, err = s.Jobs(10, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, job := range jobs {
		if job.ID == cancelled.ID {
			t.Fatalf("cancelled job %d still listed", cancelled.ID)
		}
	}
}
