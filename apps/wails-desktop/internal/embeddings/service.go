package embeddings

import "context"

// LiteRTService is the WebView's handle on the LiteRT runtime. Only these methods
// are exposed to the frontend: LiteRTRuntime itself also has Embed and Close,
// which the UI must not be able to call. Wails binds every exported method of a
// registered service, so the wrapper is what limits the surface.
type LiteRTService struct {
	runtime *LiteRTRuntime
}

// NewLiteRTService wraps runtime for application.NewService.
func NewLiteRTService(runtime *LiteRTRuntime) *LiteRTService {
	return &LiteRTService{runtime: runtime}
}

// Status reports the latest runtime download progress. The UI calls it when
// it opens, to catch a download that started before it subscribed.
func (s *LiteRTService) Status() Progress {
	return s.runtime.Status()
}

// Prepare downloads and verifies the LiteRT runtime. It is idempotent and
// safe to call again; progress arrives through ProgressEvent. The UI calls it
// when the user enables local AI, so the first embed does not pay the cost.
func (s *LiteRTService) Prepare() error {
	// No request context here: a bound method has none injected, and a cold
	// download can take minutes. Cancellation would need a Wails shutdown
	// hook, not a timeout.
	return s.runtime.Prepare(context.Background())
}

// ModelName is the configured embedding model's store key ("" when none).
func (s *LiteRTService) ModelName() string {
	return s.runtime.Model()
}

// ModelConfigured reports whether a .tflite model is set. Until one ships,
// the settings page shows the runtime row only.
func (s *LiteRTService) ModelConfigured() bool {
	return s.runtime.Configured()
}
