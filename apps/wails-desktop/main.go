package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"

	"github.com/adrg/xdg"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/auth"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/buildinfo"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/embeddings"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/github"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/releases"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/repoingest"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/reveal"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/telemetry"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/updater"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/windowstate"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/worker"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// The frontend build (frontend/dist) is embedded into the binary.
//
//go:embed all:frontend/dist
var assets embed.FS

const appID = "com.tigawanna.tangerine"

func init() {
	// Typed event for the generated bindings (frontend/bindings/events).
	application.RegisterEvent[auth.SessionInfo](auth.ChangedEvent)
	application.RegisterEvent[repoingest.IngestProgress](repoingest.IngestProgressEvent)
	application.RegisterEvent[embeddings.Progress](embeddings.ProgressEvent)
	application.RegisterEvent[telemetry.Sample](telemetry.SampleEvent)
	application.RegisterEvent[telemetry.Spike](telemetry.SpikeEvent)
}

func main() {
	// `wails3 dev` only: apps/wails-desktop/.env (see .env.example).
	loadDevEnv(".env")
	logger := newLogger()

	authService := auth.NewService(auth.LoadConfig(), logger)
	auth.OnSignedIn(authService, focusMainWindow)

	// Background jobs: their own SQLite file under $XDG_DATA_HOME/Tangerine
	// (~/.local/share/Tangerine on Linux). Register job handlers with worker.RegisterJobHandler.
	dataDir := filepath.Join(xdg.DataHome, "Tangerine")
	jobs := worker.NewJobQueueService(filepath.Join(dataDir, "jobs.db"), logger)

	// Repo ingest: crawls owned + starred repos into the Turso store
	// (tangerine.db), fetches READMEs, embeds. Set TANGERINE_GITHUB_BASE_URL to
	// replay captured responses from the internal/github/testserver mock
	// instead of hitting GitHub.
	ghOpts := github.Options{Log: logger}
	if baseURL := os.Getenv("TANGERINE_GITHUB_BASE_URL"); baseURL != "" {
		ghOpts.BaseURL = baseURL
	}
	gh := github.New(func(context.Context) (string, error) {
		return authService.GithubAccessToken()
	}, ghOpts)

	// Local AI: the LiteRT runtime and models are downloaded on demand (see
	// the settings page's AI section); the native library is never linked into
	// the binary. The model manager owns the user's model choice and persists it.
	onEmbeddingProgress := func(p embeddings.Progress) {
		// Forwarded as embeddings:runtime so a long first download reads as
		// "downloading the runtime", not as a stuck embed job.
		if app := application.Get(); app != nil {
			app.Event.Emit(embeddings.ProgressEvent, p)
		}
	}
	catalog := embeddings.DefaultEmbeddingModelCatalog()
	if source := os.Getenv(embeddings.ModelEnvVar); source != "" {
		// Developer override: any bundle URL/path or plain .tflite, listed
		// first so it is easy to pick in the UI.
		catalog = append([]embeddings.EmbeddingModelDescriptor{embeddings.CustomEmbeddingModelDescriptor(source)}, catalog...)
	}
	sequenceLength := 0
	if raw := os.Getenv(embeddings.EmbeddingGemmaSequenceLengthEnvVar); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			sequenceLength = parsed
		}
	}
	// Models go in the machine-wide shared folder, so an app that downloaded
	// one (CraVfted, say) saves the others the download. Models from the old
	// per-app folder move in on first start.
	modelsDir, modelsDirErr := embeddings.SharedModelsDir()
	if modelsDirErr != nil {
		modelsDir = filepath.Join(xdg.CacheHome, "litert-models")
	}
	embeddings.AdoptModels(modelsDir, []string{filepath.Join(xdg.CacheHome, "Tangerine", "embeddings")}, func(format string, args ...any) {
		logger.Info(fmt.Sprintf(format, args...))
	})
	// The pacer holds the user's Settings → AI / Embeddings choices (local AI
	// and embedding on/off, cool-down, cores) and rests between background
	// embeds so a local model doesn't hold the CPU at full load. The model
	// manager reads the core mode from it to open the model with the right
	// thread count.
	embeddingPacer := embeddings.NewPacer(filepath.Join(xdg.ConfigHome, "Tangerine", "embeddings-indexer.json"))
	embeddingModels := embeddings.NewEmbeddingModelManager(embeddings.EmbeddingModelManagerOptions{
		Threads:         embeddings.ThreadsFor(embeddingPacer.Settings().Cores),
		Catalog:         catalog,
		ModelsDir:       modelsDir,
		AppName:         "Tangerine",
		PreferencesPath: filepath.Join(xdg.ConfigHome, "Tangerine", "embeddings.json"),
		SequenceLength:  sequenceLength,
		OnProgress:      onEmbeddingProgress,
	})
	defer embeddingModels.Close()

	// The stub keeps the pipeline running until a model is configured.
	embedder := repoingest.Embedder(repoingest.StubEmbedder{})
	if embeddingModels.Configured() {
		embedder = embeddingModels
	}

	repos := repoingest.NewRepoIngestService(repoingest.RepoIngestDeps{
		StorePath: filepath.Join(dataDir, "tangerine.db"),
		GitHub:    gh,
		Embedder:  embedder,
		Pacer:     embeddingPacer,
		Enqueue: func(ctx context.Context, kind string, payload any, opts ...worker.Option) error {
			return worker.Enqueue(ctx, jobs, kind, payload, opts...)
		},
		Stats: func(ctx context.Context) (worker.Stats, error) { return worker.QueueStats(ctx, jobs) },
		Viewer: func() string {
			if user := authService.Session().User; user != nil {
				return user.ID
			}
			return ""
		},
		Log: logger,
	})
	repoingest.RegisterIngestJobs(repos, jobs)
	// Switching embedding back on queues every repo left without a vector.
	embeddingPacer.OnActivate(func() {
		if _, err := repos.EmbedMissing(); err != nil {
			logger.Warn("queue missing embeddings", "error", err)
		}
	})
	// Once the queue is consuming: a full crawl if the last one is over a week
	// old (or unfinished), otherwise a once-a-day refresh of the latest changes.
	worker.OnQueueReady(jobs, func() { go repoingest.StartIngestAtLaunch(repos) })

	// Performance monitor: CPU and memory of the app and its WebView every
	// 2 s, spikes with what was running, unclean exits. Settings → Performance.
	telemetryMonitor := telemetry.NewMonitor(telemetry.Options{
		DBPath:       filepath.Join(xdg.StateHome, "Tangerine", "telemetry.db"),
		SettingsPath: filepath.Join(xdg.ConfigHome, "Tangerine", "telemetry.json"),
		Log:          logger,
		OnSample: func(sample telemetry.Sample) {
			if app := application.Get(); app != nil {
				app.Event.Emit(telemetry.SampleEvent, sample)
			}
		},
		OnSpike: func(spike telemetry.Spike) {
			if app := application.Get(); app != nil {
				app.Event.Emit(telemetry.SpikeEvent, spike)
			}
		},
	})

	// Shared by the version list (internal/releases) and the in-place updater
	// (internal/updater), so both read the same tags and pick the same build.
	releaseOptions := releases.Options{
		Repository:     "tigawanna/tangerine",
		TagPrefix:      "desktop-v",
		CurrentVersion: buildinfo.Version,
		DevBuild:       updater.IsDevBuild(buildinfo.Version),
		MatchAsset:     releases.AssetMatcher("tangerine", goruntime.GOOS, goruntime.GOARCH),
		DownloadDir:    filepath.Join(xdg.UserDirs.Download, buildinfo.Name),
		Reveal:         reveal.Path,
	}
	releasesService := releases.NewReleasesService(releaseOptions)

	app := application.New(application.Options{
		Name:        "Tangerine",
		Description: "Tangerine desktop",
		Logger:      logger,
		Services: []application.Service{
			application.NewService(authService),
			// Before jobs: the store opens before handlers run, closes after.
			application.NewService(repos),
			application.NewService(jobs),
			application.NewService(embeddings.NewLiteRTService(embeddingModels, embeddingPacer)),
			application.NewService(telemetry.NewService(telemetryMonitor)),
			// Versions for the status bar and Settings → About. Bound to the
			// page as ReleasesService: Info, Refresh, InstallUpdate,
			// DownloadVersion and RevealDownload are callable from JS. A newer
			// version installs in place (below); an earlier one is downloaded
			// into ~/Downloads/Tangerine/<version>/.
			application.NewService(releasesService),
		},
		// One window: a second launch focuses the first instead.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: appID,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				focusMainWindow()
			},
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		// Must match the .desktop file name so the dock shows the right icon.
		Linux: application.LinuxOptions{ApplicationID: appID},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	windowOptions := application.WebviewWindowOptions{
		Title:  "Tangerine",
		Width:  1280,
		Height: 840,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(27, 25, 19),
		URL:              "/",
	}
	// Open the way the user left it: same size, and maximised or full screen if it was.
	windowStatePath := filepath.Join(xdg.StateHome, "Tangerine", "window.json")
	windowstate.Restore(windowStatePath, &windowOptions)
	window := app.Window.NewWithOptions(windowOptions)
	windowstate.Remember(window, windowStatePath, windowOptions, logger)

	// The Wails updater needs the app, so it is wired after application.New.
	// SetInstaller then lets ReleasesService.InstallUpdate (the page's "Update
	// now") open the update window. Dev builds (0.0.0) skip all of this.
	if err := updater.Init(app, logger, releaseOptions); err == nil {
		releases.SetInstaller(releasesService, updater.Installer(app))
	} else if !updater.IsDevBuild(buildinfo.Version) {
		logger.Error("updater unavailable", "error", err)
	}
	updater.CheckOnLaunch(app, logger)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// focusMainWindow brings the app forward after the browser hands back.
func focusMainWindow() {
	app := application.Get()
	if app == nil {
		return
	}
	windows := app.Window.GetAll()
	if len(windows) == 0 {
		return
	}
	windows[0].Show()
	windows[0].Focus()
}

// newLogger logs to stderr; TANGERINE_LOG_LEVEL=debug for more.
func newLogger() *slog.Logger {
	level := slog.LevelInfo
	switch strings.ToLower(os.Getenv("TANGERINE_LOG_LEVEL")) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
}
