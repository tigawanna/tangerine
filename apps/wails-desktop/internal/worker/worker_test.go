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
