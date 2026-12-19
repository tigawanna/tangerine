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
	// ChunkDocument splits body into the pieces this runtime can embed,
	// each with prefix in front.
	ChunkDocument(ctx context.Context, prefix, body string) []string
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

// Settings returns the user's local AI and embedding settings: the two
// on/off switches, cool-down and how many cores an embed may use.
func (s *LiteRTService) Settings() EmbeddingSettings { return s.pacer.Settings() }

// SetSettings saves new settings and applies them: the model manager gets the
// new thread count (it reopens the model on the next embed), the pacer the
// rest. Switching embedding off makes queued embed jobs stop at their next
// chunk; switching it on queues every repo still missing a vector.
func (s *LiteRTService) SetSettings(settings EmbeddingSettings) (EmbeddingSettings, error) {
	settings = settings.normalized()
	s.models.SetThreads(ThreadsFor(settings.Cores))
	if err := s.pacer.SetSettings(settings); err != nil {
		return s.pacer.Settings(), err
	}
	return settings, nil
}

// CoreThreads reports how many threads each core mode means on this machine,
// so the page can say "2 of 8 threads" rather than just "balanced".
func (s *LiteRTService) CoreThreads() map[CoreMode]int {
	return map[CoreMode]int{CoresBalanced: ThreadsFor(CoresBalanced), CoresAll: ThreadsFor(CoresAll)}
}

// Throttled reports whether embedding is resting longer on its own because
// the machine is under heavy load (throttle.go).
func (s *LiteRTService) Throttled() bool { return s.pacer.Throttled() }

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
