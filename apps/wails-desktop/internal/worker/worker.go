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
	"sync/atomic"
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
// service for its lifecycle, plus the activity view the embeddings page uses
// (Activity, Jobs, DeadJobs, and their actions).
type JobQueueService struct {
	path string
	log  *slog.Logger

	mu       sync.RWMutex
	handlers map[string]JobHandler
	onReady  []func()

	// running maps a message ID being handled to its cancel function, so the
	// activity page can stop a job that is already running.
	runningMu sync.Mutex
	running   map[int64]context.CancelFunc

	// pausedUntil is when a pause ends (Unix ms, 0: not paused); see
	// pause.go. pausedMu guards held, the jobs a pause handed back, which
	// Resume brings forward.
	pausedUntil atomic.Int64
	pausedMu    sync.Mutex
	held        map[int64]bool

	db     *sql.DB
	q      *queue.Queue
	cancel context.CancelFunc
	done   chan struct{}
}

// NewJobQueueService prepares a worker whose queue lives at path. Nothing opens until
// the app starts.
func NewJobQueueService(path string, log *slog.Logger) *JobQueueService {
	return &JobQueueService{
		path:     path,
		log:      log.With("component", "worker"),
		handlers: map[string]JobHandler{},
		running:  map[int64]context.CancelFunc{},
		held:     map[int64]bool{},
	}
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
	// OldestWaitMs is how long the oldest due message has waited to be
	// taken: when it grows, nothing is consuming.
	OldestWaitMs int64 `json:"oldestWaitMs"`
	// PausedUntil is when a pause ends (Unix ms, 0: not paused).
	PausedUntil int64 `json:"pausedUntil,omitempty"`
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
	out := Stats{PausedUntil: s.pausedUntil.Load()}
	if s.pausedFor() == 0 {
		out.PausedUntil = 0 // over, even if nothing has cleared it yet
	}
	for _, sub := range subs {
		out.Waiting += sub.Waiting
		out.Delayed += sub.Delayed
		out.Running += sub.Held
		out.Dead += sub.Dead
		if wait := sub.OldestWait.Milliseconds(); wait > out.OldestWaitMs {
			out.OldestWaitMs = wait
		}
	}
	return out, nil
}

// Activity reports the queue's backlog to the WebView. Bound: the embeddings
// page polls it to show what the worker is doing.
func (s *JobQueueService) Activity() (Stats, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return QueueStats(ctx, s)
}

// QueueJob is one message still in the queue, for the activity page.
type QueueJob struct {
	ID      int64  `json:"id"`
	Kind    string `json:"kind"`
	Payload string `json:"payload"`
	// State is "running" (held by a worker), "waiting" (ready now) or
	// "delayed" (retry backoff).
	State   string `json:"state"`
	RunAt   string `json:"runAt"`
	Attempt int    `json:"attempt"`
	Error   string `json:"error"`
}

// queueStateHeld is _liustack_queue_deliveries.state for a message a Consume
// holds. The queue uses 0 for waiting and 1 for held (3/4 for the dead
// consumer); the version is pinned by go.mod.
const queueStateHeld = 1

// Jobs lists one page of the messages still in the queue, soonest first, dead
// letters excluded (DeadJobs has those, with their actions). Bound: the
// embeddings activity tab shows it.
//
// It reads the queue's delivery table directly: liustack/sqlite exposes
// counts and dead letters but no listing of the live backlog.
func (s *JobQueueService) Jobs(limit int, offset int) ([]QueueJob, error) {
	if s.db == nil {
		return nil, errors.New("worker: not started")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.msg, d.state, d.run_at, d.attempt, coalesce(d.error, ''), q.body
		FROM _liustack_queue_deliveries d
		JOIN _liustack_queue q ON q.id = d.msg
		WHERE d.queue = ?1 AND d.dead_at IS NULL
		ORDER BY d.run_at, d.msg
		LIMIT ?2 OFFSET ?3`, QueueName, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now().UnixMilli()
	out := []QueueJob{}
	for rows.Next() {
		var (
			id, state, runAt int64
			attempt          int64
			jobError         string
			body             []byte
		)
		if err := rows.Scan(&id, &state, &runAt, &attempt, &jobError, &body); err != nil {
			return nil, err
		}
		var queued QueuedJob
		_ = json.Unmarshal(body, &queued)
		job := QueueJob{
			ID:      id,
			Kind:    queued.Kind,
			Payload: string(queued.Payload),
			RunAt:   time.UnixMilli(runAt).UTC().Format(time.RFC3339),
			Attempt: int(attempt),
			Error:   jobError,
		}
		switch {
		case state == queueStateHeld:
			job.State = "running"
		case runAt > now:
			job.State = "delayed"
		default:
			job.State = "waiting"
		}
		out = append(out, job)
	}
	return out, rows.Err()
}

// DeadJob is one message the queue gave up on.
type DeadJob struct {
	ID      int64  `json:"id"`
	Kind    string `json:"kind"`
	Payload string `json:"payload"`
	Error   string `json:"error"`
	DeadAt  string `json:"deadAt"`
}

// DeadJobs lists one page of dead messages, oldest first. Bound: the
// embeddings page shows them with requeue and delete actions.
func (s *JobQueueService) DeadJobs(limit int, offset int) ([]DeadJob, error) {
	if s.q == nil {
		return nil, errors.New("worker: not started")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	// The queue hands out dead messages in order, n at a time: read up to the
	// end of this page, then drop the ones before it.
	if limit+offset > 500 {
		return nil, errors.New("worker: dead letters page is too deep")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	messages, err := s.q.Dead(ctx, limit+offset)
	if err != nil {
		return nil, err
	}
	if offset > len(messages) {
		messages = nil
	} else {
		messages = messages[offset:]
	}
	out := make([]DeadJob, 0, len(messages))
	for _, message := range messages {
		var job QueuedJob
		_ = json.Unmarshal(message.Body, &job)
		dead := DeadJob{
			ID:      message.ID,
			Kind:    job.Kind,
			Payload: string(job.Payload),
			Error:   message.Error,
		}
		if !message.DeadAt.IsZero() {
			dead.DeadAt = message.DeadAt.UTC().Format(time.RFC3339)
		}
		out = append(out, dead)
	}
	return out, nil
}

// RequeueDead puts dead messages back in the queue and returns how many
// moved. Bound: after a fix (or a model download), the page can retry them.
func (s *JobQueueService) RequeueDead(ids []int64) (int, error) {
	if s.q == nil {
		return 0, errors.New("worker: not started")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.q.Requeue(ctx, ids)
}

// DeleteDead drops dead messages for good and returns how many went away.
// Bound: a job that can never succeed should not sit in the queue forever.
func (s *JobQueueService) DeleteDead(ids []int64) (int, error) {
	if s.q == nil {
		return 0, errors.New("worker: not started")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.q.Delete(ctx, ids)
}

// ForceRunNow makes a waiting or delayed message due immediately and reports
// whether it moved. A held (running) message is left alone: it is already
// running. Bound: the activity page's "run now" on a row in retry backoff.
func (s *JobQueueService) ForceRunNow(id int64) (bool, error) {
	if s.db == nil {
		return false, errors.New("worker: not started")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// Same write the queue's own retry does: state 0 (not held), due now.
	result, err := s.db.ExecContext(ctx,
		`UPDATE _liustack_queue_deliveries SET run_at = ?1 WHERE msg = ?2 AND state = 0`,
		time.Now().UnixMilli(), id)
	if err != nil {
		return false, err
	}
	moved, err := result.RowsAffected()
	return moved > 0, err
}

// CancelJob stops a message and reports whether it did. A running job is
// cancelled through its context; a waiting or delayed one has its delivery
// removed so it never runs. Bound: the activity page's "cancel" on a row.
func (s *JobQueueService) CancelJob(id int64) (bool, error) {
	s.runningMu.Lock()
	cancel, running := s.running[id]
	s.runningMu.Unlock()
	if running {
		cancel()
		return true, nil
	}
	if s.db == nil {
		return false, errors.New("worker: not started")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// One transaction: drop the delivery only while it is not held, then the
	// message itself if nothing else delivers it. A consumer that took it in
	// between flips state to held, so the conditional delete hits 0 rows.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx,
		`DELETE FROM _liustack_queue_deliveries WHERE msg = ?1 AND state = 0`, id)
	if err != nil {
		return false, err
	}
	removed, err := result.RowsAffected()
	if err != nil || removed == 0 {
		return false, err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM _liustack_queue WHERE id = ?1
			AND NOT EXISTS (SELECT 1 FROM _liustack_queue_deliveries WHERE msg = ?1)`, id); err != nil {
		return false, err
	}
	return true, tx.Commit()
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
		// A kind with no handler comes from an older build (e.g. a renamed
		// job): no retry can register one, so drop it instead of letting it
		// bounce in the backoff for hours.
		s.log.Warn("dropping job with no registered handler", "id", m.ID, "kind", queuedJob.Kind)
		return nil
	}
	// Paused: hand the job back for when the pause ends, untouched.
	if left := s.pausedFor(); left > 0 {
		return s.holdForPause(m.ID, left)
	}
	// A per-job context so CancelJob can stop this one handler without
	// touching the consume loop or its siblings.
	jobCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.runningMu.Lock()
	s.running[m.ID] = cancel
	s.runningMu.Unlock()
	defer func() {
		s.runningMu.Lock()
		delete(s.running, m.ID)
		s.runningMu.Unlock()
	}()
	err := handler(jobCtx, queuedJob)
	if jobCtx.Err() != nil && err != nil {
		// Stopped by Pause: run it again when the pause ends.
		if left := s.pausedFor(); left > 0 {
			return s.holdForPause(m.ID, left)
		}
		// Cancelled from the UI: the job is done, not failed, so the queue
		// must not retry it.
		return nil
	}
	return err
}
