package embeddings

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// Pacer keeps background embedding from holding the CPU at full load. After
// each embed it sets a "not before" time, and the next embed waits for it, so
// the model is busy only part of the time and rests longer as the CPU heats
// up. Ported from CraVfted (internal/embeddings/pacing.go there), where an
// unpaced pass held an i5-8365U at its 98–99 °C limit and pacing brought the
// average down about 20 °C.
//
// Why one shared Pacer and not a sleep inside each job: the worker runs up
// to four jobs at once (worker.MaxConcurrentJobs). If each job slept after
// its own embed, another job's embed would simply fill the gap and the CPU
// would never rest. The Pacer is shared by every job, so the rest is global.
//
// The user can turn it off (Embeddings → Models, "Cool down between
// embeds"); the choice is saved in a small JSON file.
type Pacer struct {
	path string

	// on is the user's switch. atomic.Bool is a bool that goroutines can read
	// and write at the same time without a mutex: Settings writes it while
	// job goroutines read it, and neither waits.
	on atomic.Bool

	// mu guards notBefore. It is held only to read or move that one time,
	// never while sleeping or embedding: a job that slept holding it would
	// block every other job from even checking the time, and Stop could not
	// get through until the sleep ended.
	mu        sync.Mutex
	notBefore time.Time
}

// maxRest bounds one rest, in case a single embed was unusually slow.
const maxRest = 3 * time.Second

type pacerPrefs struct {
	// The struct tag names the key in the JSON file.
	CoolDown bool `json:"coolDown"`
}

// NewPacer loads the saved switch from path (on when the file or key is
// missing). An empty path keeps the switch in memory only, for tests.
func NewPacer(path string) *Pacer {
	p := &Pacer{path: path}
	prefs := pacerPrefs{CoolDown: true}
	if raw, err := os.ReadFile(path); err == nil {
		// Decoding over the defaults keeps CoolDown true when the key is
		// missing from an older file.
		_ = json.Unmarshal(raw, &prefs)
	}
	p.on.Store(prefs.CoolDown)
	return p
}

// CoolDown reports whether embeds rest between each other.
func (p *Pacer) CoolDown() bool { return p.on.Load() }

// SetCoolDown turns the rests on or off and saves the choice (temporary file
// plus rename, so a crash never leaves half a file). Turning it off also
// drops a pending rest, so the next embed starts at once.
func (p *Pacer) SetCoolDown(on bool) error {
	p.on.Store(on)
	if !on {
		p.mu.Lock()
		p.notBefore = time.Time{} // the zero value: already in the past
		p.mu.Unlock()
	}
	if p.path == "" {
		return nil
	}
	raw, err := json.Marshal(pacerPrefs{CoolDown: on})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o755); err != nil {
		return err
	}
	temporary := p.path + ".part"
	if err := os.WriteFile(temporary, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(temporary, p.path)
}

// Wait blocks until the rest after the previous embed is over, or ctx ends
// (Stop all, Pause, app exit), whichever is first.
func (p *Pacer) Wait(ctx context.Context) error {
	for {
		if !p.on.Load() {
			return nil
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
		// notBefore further out.
	}
}

// Done records an embed that took busy and sets the next rest from the CPU
// temperature: busy time × (1 − duty) / duty.
func (p *Pacer) Done(busy time.Duration) {
	if !p.on.Load() {
		return
	}
	share := duty(cpuTempC())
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
