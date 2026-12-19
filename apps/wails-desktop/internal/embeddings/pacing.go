package embeddings

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

// Pacer keeps background embedding from holding the CPU at full load, and is
// where the user's EmbeddingSettings live while the app runs. After each
// embed it sets a "not before" time, and the next embed waits for it, so the
// model is busy only part of the time and rests longer as the CPU heats up.
// Ported from CraVfted (internal/embeddings/pacing.go there), where an
// unpaced pass held an i5-8365U at its 98–99 °C limit and pacing brought the
// average down about 20 °C.
//
// Why one shared Pacer and not a sleep inside each job: the worker runs up
// to four jobs at once (worker.MaxConcurrentJobs). If each job slept after
// its own embed, another job's embed would simply fill the gap and the CPU
// would never rest. The Pacer is shared by every job, so the rest is global.
//
// With cool-down off there are no rests, except when the machine is under
// heavy load (throttle.go): then the Pacer adds them on its own.
type Pacer struct {
	path string

	// settings is swapped whole by SetSettings and read by job goroutines.
	// atomic.Pointer lets both happen at once without a mutex; the struct
	// behind a stored pointer is never modified.
	settings atomic.Pointer[EmbeddingSettings]
	// throttled is whether the last embed's rest came from the automatic
	// cool-down, for the Embeddings page.
	throttled atomic.Bool

	// onActivate runs when embedding is switched back on, so the repos left
	// unembedded while it was off get queued again (main.go wires it to
	// EmbedMissing). Set once at startup, before any job runs.
	onActivate func()

	// mu guards notBefore. It is held only to read or move that one time,
	// never while sleeping or embedding: a job that slept holding it would
	// block every other job from even checking the time, and Stop could not
	// get through until the sleep ended.
	mu        sync.Mutex
	notBefore time.Time
}

// ErrEmbeddingOff is what Wait returns while embedding is switched off. The
// embed job drops its work on it; switching back on queues it again.
var ErrEmbeddingOff = errors.New("embeddings: background embedding is off")

// maxRest bounds one rest, in case a single embed was unusually slow.
const maxRest = 3 * time.Second

// NewPacer loads the saved settings from path (defaults when the file or a
// key is missing). An empty path keeps them in memory only, for tests.
func NewPacer(path string) *Pacer {
	p := &Pacer{path: path}
	settings := LoadEmbeddingSettings(path)
	p.settings.Store(&settings)
	return p
}

// OnActivate sets the func run when embedding is switched back on. It is a
// package-level-style setter rather than a field so main.go can wire it
// after building the ingest service, which itself needs the Pacer.
func (p *Pacer) OnActivate(fn func()) { p.onActivate = fn }

// Settings returns the current settings.
func (p *Pacer) Settings() EmbeddingSettings { return *p.settings.Load() }

// Active reports whether background embedding may run.
func (p *Pacer) Active() bool { return p.Settings().Active() }

// CoolDown reports whether embeds rest between each other.
func (p *Pacer) CoolDown() bool { return p.Settings().CoolDown }

// Throttled reports whether the automatic cool-down set the latest rest.
func (p *Pacer) Throttled() bool { return p.throttled.Load() }

// SetSettings stores and saves new settings. Turning cool-down off drops a
// pending rest, so the next embed starts at once; switching embedding back on
// runs onActivate.
func (p *Pacer) SetSettings(next EmbeddingSettings) error {
	next = next.normalized()
	previous := p.Settings()
	p.settings.Store(&next)
	if !next.CoolDown {
		p.mu.Lock()
		p.notBefore = time.Time{} // the zero value: already in the past
		p.mu.Unlock()
	}
	if err := saveEmbeddingSettings(p.path, next); err != nil {
		return err
	}
	if next.Active() && !previous.Active() && p.onActivate != nil {
		// A goroutine: onActivate reads the store and enqueues jobs, which
		// can take a moment, and the Settings call should return at once.
		go p.onActivate()
	}
	return nil
}

// Wait blocks until the rest after the previous embed is over, or ctx ends
// (Stop all, Pause, app exit), whichever is first. It returns ErrEmbeddingOff
// at once while embedding is switched off.
func (p *Pacer) Wait(ctx context.Context) error {
	for {
		if !p.Active() {
			return ErrEmbeddingOff
		}
		p.mu.Lock()
		pause := time.Until(p.notBefore)
		p.mu.Unlock() // unlocked before sleeping; see the note on mu
		if pause <= 0 {
			return nil
		}
		timer := time.NewTimer(pause)
		// select waits for whichever comes first: the rest ending or ctx
		// being cancelled.
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		// Loop: another job may have embedded meanwhile and pushed
		// notBefore further out, or embedding may have been switched off.
	}
}

// Done records an embed that took busy and sets the next rest from the
// cool-down switch and the machine's load: busy × (1 − share) / share.
func (p *Pacer) Done(busy time.Duration) {
	share, throttled := paceShare(p.CoolDown(), readMachineSignal())
	p.throttled.Store(throttled)
	if share >= 1 || share <= 0 {
		return
	}
	pause := min(time.Duration(float64(busy)*(1-share)/share), maxRest)
	p.mu.Lock()
	p.notBefore = time.Now().Add(pause)
	p.mu.Unlock()
}

// duty is the share of time embedding may be busy, given the CPU package
// temperature (ok false: the machine doesn't report one).
func duty(tempC float64, ok bool) float64 {
	switch {
	case !ok || tempC < 80:
		return 0.5 // busy as long as it rests
	case tempC < 90:
		return 1.0 / 3 // rests twice as long as it works
	default:
		return 0.2 // near the throttle point: rests four times as long
	}
}
