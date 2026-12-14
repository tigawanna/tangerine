// Package worker is the scaffold for Tangerine's background job engine: the Go
// counterpart of the Conveyor queue in the Deno desktop (apps/deno-desktop).
//
// Jobs live in their own SQLite file (liustack/sqlite + its queue package):
// durable on publish, retried on error or panic, dead-lettered after repeated
// failure. The main app data (repos, embeddings for RAG) is meant to live in a
// separate Turso database (package store).
//
// Register a JobHandler per Kind with RegisterJobHandler before the service
// starts, e.g. in main.go (package repoingest registers the repo ingest's):
//
//	jobs := worker.NewJobQueueService(path, logger)
//	worker.RegisterJobHandler(jobs, "repo.sync", func(ctx context.Context, job worker.QueuedJob) error { ... })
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
	"time"

	"github.com/liustack/sqlite"
	"github.com/liustack/sqlite/queue"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// QueueName is the single queue every job goes through; Kind routes it.
const QueueName = "jobs"

// QueuedJob is one message on the queue.
type QueuedJob struct {
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
}

// JobHandler processes one job. Return nil when done; an error (or a panic)
// retries it later, and after repeated failures the queue keeps it as dead.
type JobHandler func(ctx context.Context, job QueuedJob) error

// JobQueueService owns the queue database and the consume loop. It is a Wails
// service for its lifecycle only: it binds no methods to the WebView yet.
type JobQueueService struct {
	path string
	log  *slog.Logger

	mu       sync.RWMutex
	handlers map[string]JobHandler
	onReady  []func()

	db     *sql.DB
	q      *queue.Queue
	cancel context.CancelFunc
	done   chan struct{}
}

// NewJobQueueService prepares a worker whose queue lives at path. Nothing opens until
// the app starts.
func NewJobQueueService(path string, log *slog.Logger) *JobQueueService {
	return &JobQueueService{path: path, log: log.With("component", "worker"), handlers: map[string]JobHandler{}}
}

// RegisterJobHandler registers handler for kind. A function, not a method, so
// Wails does not try to bind it to the WebView.
func RegisterJobHandler(s *JobQueueService, kind string, handler JobHandler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[kind] = handler
}

// OnQueueReady registers fn to run once, right after the queue starts
// consuming. This lets another service enqueue only after the queue exists.
// A function, not a method, so Wails does not bind it to the WebView.
func OnQueueReady(s *JobQueueService, fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onReady = append(s.onReady, fn)
}

// Option tunes Enqueue: Dedup, Delay.
type Option = queue.PublishOption

// Dedup lets only one job with key into the queue: a second Enqueue with it
// does nothing until 24 hours after the first was handled. Put a run id in
// keys that must run again in a later run.
func Dedup(key string) Option { return queue.Dedup(key) }

// Delay holds a job back for d.
func Delay(d time.Duration) Option { return queue.Delay(d) }

// RetryIn, returned by a JobHandler, gives the job back to run again after d
// without counting it as a failed attempt: for a service that asks us to
// wait (GitHub rate limits).
func RetryIn(d time.Duration) error {
	if d < time.Second {
		d = time.Second
	}
	return queue.RetryIn(d)
}

// MaxConcurrentJobs is how many queued jobs may run at once.
const MaxConcurrentJobs = 4

// Stats is the queue's backlog.
type Stats struct {
	Waiting int `json:"waiting"` // ready to run
	Delayed int `json:"delayed"` // waiting out a delay or retry
	Running int `json:"running"`
	Dead    int `json:"dead"` // gave up after repeated failures
}

// QueueStats reports the backlog.
func QueueStats(ctx context.Context, s *JobQueueService) (Stats, error) {
	if s.q == nil {
		return Stats{}, errors.New("worker: not started")
	}
	subs, err := s.q.Stats(ctx)
	if err != nil {
		return Stats{}, err
	}
	var out Stats
	for _, sub := range subs {
		out.Waiting += sub.Waiting
		out.Delayed += sub.Delayed
		out.Running += sub.Held
		out.Dead += sub.Dead
	}
	return out, nil
}

// Enqueue publishes a job. The message is on disk when it returns.
func Enqueue(ctx context.Context, s *JobQueueService, kind string, payload any, opts ...Option) error {
	if s.q == nil {
		return errors.New("worker: not started")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	body, err := json.Marshal(QueuedJob{Kind: kind, Payload: raw})
	if err != nil {
		return err
	}
	return s.q.Publish(ctx, body, opts...)
}

// ServiceStartup opens the queue database and starts consuming.
func (s *JobQueueService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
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
		err := q.Consume(runCtx, s.dispatchQueuedJob, queue.Workers(MaxConcurrentJobs))
		if err != nil && !errors.Is(err, context.Canceled) {
			s.log.Error("consume stopped", "error", err)
		}
	}()
	s.mu.RLock()
	ready := append([]func(){}, s.onReady...)
	s.mu.RUnlock()
	for _, fn := range ready {
		fn()
	}
	s.log.Info("worker started", "db", s.path)
	return nil
}

// ServiceShutdown stops consuming and closes the database.
func (s *JobQueueService) ServiceShutdown() error {
	if s.cancel != nil {
		s.cancel()
		<-s.done
	}
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func (s *JobQueueService) dispatchQueuedJob(ctx context.Context, m *queue.Message) error {
	var queuedJob QueuedJob
	if err := json.Unmarshal(m.Body, &queuedJob); err != nil {
		s.log.Error("dropping malformed job", "id", m.ID, "error", err)
		return nil // A retry cannot fix a bad body.
	}
	s.mu.RLock()
	handler, ok := s.handlers[queuedJob.Kind]
	s.mu.RUnlock()
	if !ok {
		s.log.Warn("no job handler registered; will retry", "id", m.ID, "kind", queuedJob.Kind)
		return fmt.Errorf("worker: no job handler for %q", queuedJob.Kind)
	}
	return handler(ctx, queuedJob)
}
