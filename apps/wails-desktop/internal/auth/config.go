// Package auth signs the Wails desktop app in to apps/api (Better Auth +
// GitHub) through the system browser. It is the Go port of the Deno preload in
// apps/deno-desktop/deno/auth: PKCE and a 127.0.0.1 loopback in the native process,
// apps/web /auth in the browser, then POST /api/auth/electron/token.
//
// The WebView never sees the PKCE verifier or the session token; it asks this
// service for the session (user profile) and, when it needs GitHub, for a
// short-lived GitHub access token. See docs/auth.md.
package auth

import (
	"os"
	"strconv"
	"strings"
)

// Build-time defaults (local dev ports from docs/auth.md). Override per build:
//
//	-ldflags "-X github.com/tigawanna/tangerine/apps/wails-desktop/internal/auth.apiBaseURL=https://..."
var (
	apiBaseURL   = "http://localhost:5000"
	signInURL    = "http://localhost:3064/auth"
	loopbackPort = "17833" // Deno desktop uses 17832
)

const (
	// ProtocolScheme must match ELECTRON_PROTOCOL_SCHEME in packages/auth.
	ProtocolScheme = "com.tigawanna.tangerine"
	// TrustedOrigin is sent as Origin on every API call. apps/api lists it in
	// trustedOrigins (ELECTRON_TRUSTED_ORIGIN); Better Auth CSRF needs it.
	TrustedOrigin = ProtocolScheme + ":/"
	// ClientID is the Better Auth electron() plugin client id.
	ClientID = "electron"
)

// Config is resolved once at startup from build defaults and env overrides.
type Config struct {
	// APIBaseURL is apps/api (token exchange + session). Never the web origin.
	APIBaseURL string
	// SignInURL is the apps/web page that runs GitHub OAuth for the desktop.
	SignInURL string
	// LoopbackPort is the preferred port; a busy port falls back to a random one.
	LoopbackPort int
}

// LoadConfig applies env overrides on top of the build-time defaults. The
// Deno app's variable names are accepted too, so one .env serves both.
func LoadConfig() Config {
	port, err := strconv.Atoi(envOr([]string{"TANGERINE_LOOPBACK_PORT", "DESKTOP_AUTH_LOOPBACK_PORT"}, loopbackPort))
	if err != nil || port <= 0 {
		port = 17833
	}
	return Config{
		APIBaseURL:   strings.TrimRight(envOr([]string{"TANGERINE_API_URL", "VITE_API_URL"}, apiBaseURL), "/"),
		SignInURL:    envOr([]string{"TANGERINE_SIGN_IN_URL", "VITE_SIGN_IN_URL"}, signInURL),
		LoopbackPort: port,
	}
}

// AuthBase is the Better Auth mount on apps/api.
func (c Config) AuthBase() string {
	return c.APIBaseURL + "/api/auth"
}

func envOr(names []string, fallback string) string {
	for _, name := range names {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			return value
		}
	}
	return fallback
}
