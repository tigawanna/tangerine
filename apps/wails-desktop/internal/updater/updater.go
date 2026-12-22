// Package updater installs new Tangerine releases in place with the Wails v3
// updater: it checks GitHub Releases on launch and every few hours, shows the
// built-in update window when a newer version is out, and swaps the running
// binary (or the macOS .app) for the new build.
//
// Every release must be signed: the release workflow signs each build with the
// UPDATER_SIGNING_KEY secret (cmd/release-sign), and the app checks that
// signature against the public key in updater-public-key.txt before it
// installs anything.
//
// Development builds (version 0.0.0) never update: Init and CheckOnLaunch do
// nothing and Installer returns nil, so the page offers downloads instead.
package updater

import (
	"context"
	_ "embed"
	"errors"
	"log/slog"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/buildinfo"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/releases"
)

//go:embed updater-window.html
var updaterWindowHTML string

// IsDevBuild reports whether version is a local build's placeholder rather
// than a release, so no update is offered.
func IsDevBuild(version string) bool {
	return version == "" || version == "0.0.0"
}

// Init wires the Wails updater to GitHub Releases. opts are the same options
// the releases service uses, so both read the same tags and assets.
func Init(app *application.App, logger *slog.Logger, opts releases.Options) error {
	if IsDevBuild(buildinfo.Version) {
		logger.Info("updater disabled in development builds")
		return errDevBuild
	}
	publicKey, err := updaterPublicKey()
	if err != nil {
		return err
	}
	logger.Info("updater configured", "repository", opts.Repository, "version", buildinfo.Version)
	// app.Updater is the Wails v3 updater. Init only configures it; checks
	// happen on CheckInterval, in CheckOnLaunch, and from Installer.
	return app.Updater.Init(updater.Config{
		CurrentVersion: buildinfo.Version,
		Providers:      []updater.Provider{newGithubReleaseProvider(opts)},
		PublicKey:      publicKey,
		CheckInterval:  6 * time.Hour,
		Window: &updater.BuiltinWindow{
			HTML: updaterWindowHTML,
			// The page draws its own draggable title bar and close button, and
			// lays out in two columns at this size (see updater-window.html).
			Options: updater.WindowOptions{
				Title:     "Tangerine — Update",
				Width:     720,
				Height:    500,
				Frameless: true,
			},
		},
	})
}

var errDevBuild = errors.New("updater: development build")

// CheckOnLaunch performs one silent check shortly after startup. Check alone
// opens no window, so an up-to-date launch stays quiet; the update window
// opens only when a newer release is actually available.
func CheckOnLaunch(app *application.App, logger *slog.Logger) {
	if IsDevBuild(buildinfo.Version) {
		return
	}
	// A goroutine: the check runs in the background so app.Run (and the
	// window) are not held up by a GitHub request.
	go func() {
		time.Sleep(2 * time.Second)
		ctx := context.Background()
		release, err := app.Updater.Check(ctx)
		if err != nil {
			logger.Warn("update check failed", "error", err)
			return
		}
		if release == nil {
			logger.Info("no update available", "version", buildinfo.Version)
			return
		}
		logger.Info("update available", "version", release.Version)
		if err := app.Updater.CheckAndInstall(ctx); err != nil {
			logger.Error("update install failed", "error", err)
		}
	}()
}

// Installer returns a func that hands the newest release to the update
// window, for Settings → About and the status bar. Nil in development builds.
func Installer(app *application.App) func(ctx context.Context) error {
	if IsDevBuild(buildinfo.Version) {
		return nil
	}
	return func(ctx context.Context) error { return app.Updater.CheckAndInstall(ctx) }
}
