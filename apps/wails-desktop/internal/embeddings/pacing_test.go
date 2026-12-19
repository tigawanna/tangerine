package embeddings

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPacerRestsAfterAnEmbedAndCanBeTurnedOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "embeddings-indexer.json")
	p := NewPacer(path)
	if !p.CoolDown() {
		t.Fatal("cool-down should default to on")
	}

	p.Done(200 * time.Millisecond)
	started := time.Now()
	if err := p.Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	// At most duty 0.5, so the rest is at least as long as the embed.
	if waited := time.Since(started); waited < 150*time.Millisecond {
		t.Fatalf("rested %v, want about 200ms or more", waited)
	}

	off := p.Settings()
	off.CoolDown = false
	if err := p.SetSettings(off); err != nil {
		t.Fatal(err)
	}
	p.Done(time.Second)
	started = time.Now()
	_ = p.Wait(context.Background())
	// The machine running the test may be busy, which adds automatic rests.
	if waited := time.Since(started); waited > 50*time.Millisecond && !p.Throttled() {
		t.Fatalf("rested %v with cool-down off", waited)
	}
	if NewPacer(path).CoolDown() {
		t.Fatal("cool-down off was not saved")
	}

	if err := os.WriteFile(path, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if !NewPacer(path).CoolDown() {
		t.Fatal("a file without the key should keep cool-down on")
	}
}

func TestPacerWaitStopsWhenCancelled(t *testing.T) {
	p := NewPacer("")
	p.Done(maxRest)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.Wait(ctx); err == nil {
		t.Fatal("Wait should return the context's error")
	}
}

func TestPacerWaitRefusesWhileEmbeddingIsOff(t *testing.T) {
	p := NewPacer("")
	activated := make(chan struct{}, 1)
	p.OnActivate(func() { activated <- struct{}{} })
	off := p.Settings()
	off.Enabled = false
	if err := p.SetSettings(off); err != nil {
		t.Fatal(err)
	}
	if err := p.Wait(context.Background()); err != ErrEmbeddingOff {
		t.Fatalf("Wait = %v, want ErrEmbeddingOff", err)
	}
	on := off
	on.Enabled = true
	if err := p.SetSettings(on); err != nil {
		t.Fatal(err)
	}
	select {
	case <-activated:
	case <-time.After(time.Second):
		t.Fatal("switching embedding back on should queue the missed work")
	}
}
