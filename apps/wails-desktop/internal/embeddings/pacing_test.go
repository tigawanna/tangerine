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

	if err := p.SetCoolDown(false); err != nil {
		t.Fatal(err)
	}
	p.Done(time.Second)
	started = time.Now()
	_ = p.Wait(context.Background())
	if waited := time.Since(started); waited > 50*time.Millisecond {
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
