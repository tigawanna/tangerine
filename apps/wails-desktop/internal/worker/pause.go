package worker

import (
	"context"
	"time"
)

// MaxPause bounds Pause, so background work is never off for good by
// accident.
const MaxPause = 8 * time.Hour

// pausedFor is how long the pause has left (0: not paused). pausedUntil is
// an atomic.Int64 (Unix ms), so it is read here without any lock: every
// dispatch checks it, and a mutex there would serialize the workers.
func (s *JobQueueService) pausedFor() time.Duration {
	until := s.pausedUntil.Load()
	if until == 0 {
		return 0
	}
	return max(0, time.Until(time.UnixMilli(until)))
}

// Pause holds every job for the given minutes (capped at MaxPause; 0 or
// less resumes). Running jobs are stopped and handed back to the queue for
// when the pause ends, without counting as a failed attempt. Bound: the
// status bar's and the activity page's "Pause".
func (s *JobQueueService) Pause(minutes int) {
	if minutes <= 0 {
		s.Resume()
		return
	}
	d := min(time.Duration(minutes)*time.Minute, MaxPause)
	s.pausedUntil.Store(time.Now().Add(d).UnixMilli())
	// Copy the cancel funcs under the lock, call them after: a cancelled
	// handler's deferred cleanup takes runningMu too, so cancelling while
	// holding it would make that cleanup wait on us.
	s.runningMu.Lock()
	cancels := make([]context.CancelFunc, 0, len(s.running))
	for _, cancel := range s.running {
		cancels = append(cancels, cancel)
	}
	s.runningMu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

// Resume ends a pause now and brings the jobs it held back forward, so they
// run at once instead of waiting out the rest of the pause. Bound.
func (s *JobQueueService) Resume() {
	s.pausedUntil.Store(0)
	s.pausedMu.Lock()
	ids := make([]int64, 0, len(s.held))
	for id := range s.held {
		ids = append(ids, id)
	}
	clear(s.held) // clear (Go 1.21) empties a map in place
	s.pausedMu.Unlock()
	for _, id := range ids {
		_, _ = s.ForceRunNow(id)
	}
}

// StopAll cancels every running job and removes every waiting or delayed
// one, and reports how many it touched. The next sync enqueues what is still
// needed. Bound: "Stop all".
func (s *JobQueueService) StopAll() (int, error) {
	s.runningMu.Lock()
	cancels := make([]context.CancelFunc, 0, len(s.running))
	for _, cancel := range s.running {
		cancels = append(cancels, cancel)
	}
	s.runningMu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	if s.db == nil {
		return len(cancels), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// Same two steps as CancelJob, for every message not held by a worker.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return len(cancels), err
	}
	defer tx.Rollback() // a no-op once Commit has run
	result, err := tx.ExecContext(ctx, `DELETE FROM _liustack_queue_deliveries WHERE state = 0`)
	if err != nil {
		return len(cancels), err
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return len(cancels), err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM _liustack_queue
		WHERE NOT EXISTS (SELECT 1 FROM _liustack_queue_deliveries d WHERE d.msg = _liustack_queue.id)`); err != nil {
		return len(cancels), err
	}
	return len(cancels) + int(removed), tx.Commit()
}

// holdForPause hands a job back to run when the pause ends and remembers
// it, so Resume can bring it forward. The returned error is what dispatch
// gives the queue.
func (s *JobQueueService) holdForPause(id int64, left time.Duration) error {
	s.pausedMu.Lock()
	s.held[id] = true
	s.pausedMu.Unlock()
	return RetryIn(left)
}
