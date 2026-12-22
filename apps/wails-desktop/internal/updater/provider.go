package updater

import (
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/releases"
)

// updaterPublicKeyText is the base64 Ed25519 public key release builds are
// signed with (see cmd/release-sign). The private half lives only in the
// UPDATER_SIGNING_KEY repository secret.
//
//go:embed updater-public-key.txt
var updaterPublicKeyText string

func updaterPublicKey() ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(updaterPublicKeyText))
	if err != nil || len(key) != 32 {
		return nil, errors.New("updater-public-key.txt is not a base64 32-byte Ed25519 key")
	}
	return key, nil
}

// maxSignatureBytes bounds the .sig download; a base64 Ed25519 signature is 88 bytes.
const maxSignatureBytes = 1024

// githubReleaseProvider is the updater's view of GitHub Releases. Wails ships a
// GitHub provider, but it reads versions straight from tags and only knows a
// leading "v": Tangerine's "desktop-v0.1.6" would never count as newer. This
// one reads releases through internal/releases (tag prefix, asset names) and
// requires each build's "<asset>.sig": a base64 Ed25519ph signature over the
// build's SHA-512, which the updater checks against the embedded public key.
//
// Wails calls these through its updater.Provider interface:
//   - Name: a label for logs and update events.
//   - Check: asks GitHub for a newer release and its signature (nil, nil
//     when up to date).
//   - Download: streams the chosen build into the updater, which verifies
//     the signature before swapping anything.
type githubReleaseProvider struct {
	opts releases.Options
	// client has a timeout for the small API and signature requests;
	// downloads use download, bounded by the caller's context instead.
	client   *http.Client
	download *http.Client
}

func newGithubReleaseProvider(opts releases.Options) *githubReleaseProvider {
	return &githubReleaseProvider{
		opts:     opts,
		client:   &http.Client{Timeout: 30 * time.Second},
		download: &http.Client{},
	}
}

func (p *githubReleaseProvider) Name() string { return "github" }

func (p *githubReleaseProvider) Check(ctx context.Context, req updater.CheckRequest) (*updater.Release, error) {
	list, err := releases.Fetch(ctx, p.client, p.opts)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}
	latest := list[0]
	if releases.CompareVersions(latest.Version, req.CurrentVersion) <= 0 {
		return nil, nil
	}
	assetURL := latest.AssetURL()
	if assetURL == "" {
		return nil, fmt.Errorf("updater: version %s has no build for %s/%s", latest.Version, req.Platform, req.Arch)
	}
	signature, err := p.fetchSignature(ctx, assetURL+".sig")
	if err != nil {
		return nil, err
	}
	return &updater.Release{
		Version:     latest.Version,
		Name:        latest.Name,
		Notes:       latest.Notes,
		PublishedAt: time.UnixMilli(latest.PublishedAt),
		Artifact: updater.Artifact{
			Filename: latest.AssetName,
			Filetype: strings.TrimPrefix(path.Ext(latest.AssetName), "."),
			Size:     latest.AssetSize,
			Platform: req.Platform,
			Arch:     req.Arch,
		},
		// ed25519ph signs the SHA-512 of the build, so the updater hashes the
		// download with SHA-512 and checks the signature over that.
		Verification: &updater.Verification{
			DigestAlgo:    "sha512",
			SignatureAlgo: "ed25519ph",
			Signature:     signature,
		},
		Metadata: map[string]any{
			"github.asset.url":       assetURL,
			"github.release.tag":     p.opts.TagPrefix + latest.Version,
			"github.release.htmlURL": latest.PageURL,
		},
	}, nil
}

func (p *githubReleaseProvider) fetchSignature(ctx context.Context, url string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	response, err := p.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("updater: fetch signature: %w", err)
	}
	// defer runs when the function returns, whichever return that is.
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("updater: release is not signed (%s returned %d)", url, response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxSignatureBytes))
	if err != nil {
		return nil, err
	}
	signature, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(body)))
	if err != nil || len(signature) != 64 {
		return nil, errors.New("updater: malformed signature file")
	}
	return signature, nil
}

func (p *githubReleaseProvider) Download(ctx context.Context, release *updater.Release, dst io.Writer, onProgress func(written, total int64)) error {
	url, _ := release.Metadata["github.asset.url"].(string)
	if url == "" {
		return errors.New("updater: release has no asset URL")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/octet-stream")
	response, err := p.download.Do(request)
	if err != nil {
		return fmt.Errorf("updater: download: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("updater: download: HTTP %d", response.StatusCode)
	}
	total := release.Artifact.Size
	if total == 0 {
		total = response.ContentLength
	}
	_, err = io.Copy(dst, &progressReader{r: response.Body, total: total, report: onProgress})
	return err
}

// progressReader reports bytes read so far to the update window. It wraps
// the response body: anything with a Read method satisfies io.Reader (Go
// interfaces are implicit), so io.Copy pulls through it without knowing.
type progressReader struct {
	r       io.Reader
	written int64
	total   int64
	report  func(written, total int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.written += int64(n)
		p.report(p.written, p.total)
	}
	return n, err
}
