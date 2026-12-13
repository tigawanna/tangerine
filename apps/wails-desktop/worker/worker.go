// Package worker is the scaffold for Tangerine's background job engine: the Go
// counterpart of the Conveyor queue in the Deno desktop (apps/deno-desktop).
//
// Jobs live in their own SQLite file (liustack/sqlite + its queue package):
// durable on publish, retried on error or panic, dead-lettered after repeated
// failure. The main app data (repos, embeddings for RAG) is meant to live in a
// separate Turso database; nothing here touches it yet.
//
// What is wired: open the queue DB, publish typed jobs, consume them with a
// handler per Kind. What is not: any real handler. Register yours with
// Handle before the service starts, e.g. in main.go:
//
//	jobs := worker.NewService(path, logger)
//	worker.Handle(jobs, "repo.sync", func(ctx context.Context, job worker.Job) error { ... })
package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/liustack/sqlite"
	"github.com/liustack/sqlite/queue"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// QueueName is the single queue every job goes through; Kind routes it.
const QueueName = "jobs"

// Job is one message on the queue.
type Job struct {
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
}

// Handler processes one job. Return nil when done; an error (or a panic)
// retries it later, and after repeated failures the queue keeps it as dead.
type Handler func(ctx context.Context, job Job) error

// Service owns the queue database and the consume loop. It is a Wails
// service for its lifecycle only: it binds no methods to the WebView yet.
type Service struct {
	path string
	log  *slog.Logger

	mu       sync.RWMutex
	handlers map[string]Handler

	db     *sql.DB
	q      *queue.Queue
	cancel context.CancelFunc
	done   chan struct{}
}

// NewService prepares a worker whose queue lives at path. Nothing opens until
// the app starts.
func NewService(path string, log *slog.Logger) *Service {
	return &Service{path: path, log: log.With("component", "worker"), handlers: map[string]Handler{}}
}

// Handle registers h for kind. A function, not a method, so Wails does not
// try to bind it.
func Handle(s *Service, kind string, h Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[kind] = h
}

// Enqueue publishes a job. The message is on disk when it returns.
func Enqueue(ctx context.Context, s *Service, kind string, payload any) error {
	if s.q == nil {
		return errors.New("worker: not started")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	body, err := json.Marshal(Job{Kind: kind, Payload: raw})
	if err != nil {
		return err
	}
	return s.q.Publish(ctx, body)
}

// ServiceStartup opens the queue database and starts consuming.
func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("worker: %w", err)
	}
	db, err := sqlite.Open(s.path)
	if err != nil {
		return fmt.Errorf("worker: open %s: %w", s.path, err)
	}
	q, err := queue.New(ctx, db, QueueName)
	if err != nil {
		_ = db.Close()
		return fmt.Errorf("worker: queue: %w", err)
	}
	s.db, s.q = db, q

	runCtx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.done = make(chan struct{})
	go func() {
		defer close(s.done)
		err := q.Consume(runCtx, s.dispatch)
		if err != nil && !errors.Is(err, context.Canceled) {
			s.log.Error("consume stopped", "error", err)
		}
	}()
	s.log.Info("worker started", "db", s.path)
	return nil
}

// ServiceShutdown stops consuming and closes the database.
func (s *Service) ServiceShutdown() error {
	if s.cancel != nil {
		s.cancel()
		<-s.done
	}
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func (s *Service) dispatch(ctx context.Context, m *queue.Message) error {
	var job Job
	if err := json.Unmarshal(m.Body, &job); err != nil {
		s.log.Error("dropping malformed job", "id", m.ID, "error", err)
		return nil // A retry cannot fix a bad body.
	}
	s.mu.RLock()
	h, ok := s.handlers[job.Kind]
	s.mu.RUnlock()
	if !ok {
		s.log.Warn("no handler for job; will retry", "id", m.ID, "kind", job.Kind)
		return fmt.Errorf("worker: no handler for %q", job.Kind)
	}
	return h(ctx, job)
}
