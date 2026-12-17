package embeddings

import (
	"context"
	"os"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/reveal"
)

// EmbeddingRuntime is one usable local embedding backend: LiteRTRuntime runs
// a single .tflite model, EmbeddingGemmaModel runs a .litertlm bundle. The
// EmbeddingModelManager holds whichever is active behind this interface.
type EmbeddingRuntime interface {
	Model() string
	Configured() bool
	Prepare(ctx context.Context) error
	Embed(ctx context.Context, text string) ([]float32, error)
	// EmbedQuery embeds search-query text: same space, query-side prompt.
	EmbedQuery(ctx context.Context, text string) ([]float32, error)
	// ChunkText splits a document into the pieces this runtime can embed.
	ChunkText(ctx context.Context, text string) []string
	Status() Progress
	Close() error
}

// LiteRTService is the WebView's handle on the embedding model manager. Only
// these methods are exposed to the frontend: the manager also has Embed and
// Close, which the UI must not be able to call. Wails binds every exported
// method of a registered service, so the wrapper is what limits the surface.
type LiteRTService struct {
	models *EmbeddingModelManager
	pacer  *Pacer
}

// NewLiteRTService wraps the model manager and the embedding pacer for
// application.NewService.
func NewLiteRTService(models *EmbeddingModelManager, pacer *Pacer) *LiteRTService {
	return &LiteRTService{models: models, pacer: pacer}
}

// CoolDown reports whether background embedding rests between embeds so the
// CPU stays cool (on by default).
func (s *LiteRTService) CoolDown() bool { return s.pacer.CoolDown() }

// SetCoolDown turns the rests on or off and remembers the choice.
func (s *LiteRTService) SetCoolDown(on bool) error { return s.pacer.SetCoolDown(on) }

// Status reports the latest download or preparation progress. The UI calls
// it when it opens, to catch work that started before it subscribed.
func (s *LiteRTService) Status() Progress {
	return s.models.Status()
}

// Prepare downloads the active model when needed and stages its runtime. It
// is idempotent and safe to call again; progress arrives through
// ProgressEvent. The UI calls it when the user enables local AI.
func (s *LiteRTService) Prepare() error {
	// No request context here: a bound method has none injected, and a cold
	// download can take minutes. Cancellation would need a Wails shutdown
	// hook, not a timeout.
	return s.models.Prepare(context.Background())
}

// ModelName is the active embedding model's store key ("" when none).
func (s *LiteRTService) ModelName() string {
	return s.models.Model()
}

// ModelConfigured reports whether a model is selected.
func (s *LiteRTService) ModelConfigured() bool {
	return s.models.Configured()
}

// Models lists every catalog model with its download and active state.
func (s *LiteRTService) Models() ([]EmbeddingModelStatus, error) {
	return s.models.Models()
}

// DownloadModel fetches one catalog model into the local cache. Progress
// arrives through ProgressEvent; the call returns when the file is complete.
func (s *LiteRTService) DownloadModel(id string) error {
	return s.models.DownloadModel(context.Background(), id)
}

// SelectModel makes one downloaded model the active model for every session.
func (s *LiteRTService) SelectModel(id string) error {
	return s.models.SelectModel(context.Background(), id)
}

// ActiveModel is the id of the model in use.
func (s *LiteRTService) ActiveModel() string {
	return s.models.ActiveModel()
}

// DeleteModel removes a downloaded model from the shared models folder, for
// every app that uses it (the settings page warns first, from SharedWith).
func (s *LiteRTService) DeleteModel(id string) error {
	return s.models.DeleteModel(id)
}

// RevealModel opens the system file manager on a model: the bundle selected
// when it is downloaded, otherwise the shared models folder.
func (s *LiteRTService) RevealModel(id string) error {
	if err := os.MkdirAll(s.models.ModelsDir(), 0o755); err != nil {
		return err
	}
	return reveal.Path(s.models.revealPath(id))
}

// ModelsFolder is the shared models folder, shown on the settings page.
func (s *LiteRTService) ModelsFolder() string {
	return s.models.ModelsDir()
}

// CancelDownload stops the model download in flight; a later Download
// starts over.
func (s *LiteRTService) CancelDownload() {
	s.models.CancelDownload()
}
