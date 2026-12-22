package updater

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/sha512"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/releases"
)

func TestUpdaterWindowTemplate(t *testing.T) {
	for _, needle := range []string{
		"wails:updater:error",
		"wails:updater:user:install",
		"wails:updater:user:cancel",
		"wails:updater:window:ready",
		"wails:runtime:ready",
		`data-app-name="Tangerine"`,
		`data-repo="tigawanna/tangerine"`,
		`data-tag-prefix="desktop-v"`,
	} {
		if !strings.Contains(updaterWindowHTML, needle) {
			t.Errorf("updater template is missing %q", needle)
		}
	}
	if strings.Contains(updaterWindowHTML, "<script src=") {
		t.Error("updater template must not depend on external scripts")
	}
}

func TestEmbeddedPublicKey(t *testing.T) {
	if _, err := updaterPublicKey(); err != nil {
		t.Fatal(err)
	}
}

func TestIsDevBuild(t *testing.T) {
	for version, want := range map[string]bool{"": true, "0.0.0": true, "0.1.5": false} {
		if got := IsDevBuild(version); got != want {
			t.Errorf("IsDevBuild(%q) = %v, want %v", version, got, want)
		}
	}
}

// TestSignatureRoundTrip signs a build the way cmd/release-sign does and checks
// the fetched signature verifies the way the Wails updater does (ed25519ph
// over the SHA-512 of the bytes).
func TestSignatureRoundTrip(t *testing.T) {
	build := []byte("tangerine build bytes")
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha512.Sum512(build)
	signature, err := private.Sign(nil, digest[:], &ed25519.Options{Hash: crypto.SHA512})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tangerine-linux-amd64.sig":
			_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString(signature) + "\n"))
		case "/tangerine-linux-amd64":
			_, _ = w.Write(build)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	provider := newGithubReleaseProvider(releases.Options{})
	fetched, err := provider.fetchSignature(context.Background(), server.URL+"/tangerine-linux-amd64.sig")
	if err != nil {
		t.Fatal(err)
	}
	if err := ed25519.VerifyWithOptions(public, digest[:], fetched, &ed25519.Options{Hash: crypto.SHA512}); err != nil {
		t.Fatalf("fetched signature does not verify: %v", err)
	}

	if _, err := provider.fetchSignature(context.Background(), server.URL+"/missing.sig"); err == nil {
		t.Fatal("an unsigned release must be rejected")
	}

	var downloaded bytes.Buffer
	var lastWritten int64
	release := &updater.Release{
		Artifact: updater.Artifact{Size: int64(len(build))},
		Metadata: map[string]any{"github.asset.url": server.URL + "/tangerine-linux-amd64"},
	}
	err = provider.Download(context.Background(), release, &downloaded, func(written, _ int64) { lastWritten = written })
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(downloaded.Bytes(), build) || lastWritten != int64(len(build)) {
		t.Fatalf("downloaded %d bytes (progress %d), want %d", downloaded.Len(), lastWritten, len(build))
	}
}
