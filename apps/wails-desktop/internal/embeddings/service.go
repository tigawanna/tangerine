package embeddings

import "context"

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
	Status() Progress
	Close() error
}

// LiteRTService is the WebView's handle on the embedding model manager. Only
// these methods are exposed to the frontend: the manager also has Embed and
// Close, which the UI must not be able to call. Wails binds every exported
// method of a registered service, so the wrapper is what limits the surface.
type LiteRTService struct {
	models *EmbeddingModelManager
}

// NewLiteRTService wraps the model manager for application.NewService.
func NewLiteRTService(models *EmbeddingModelManager) *LiteRTService {
	return &LiteRTService{models: models}
}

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
