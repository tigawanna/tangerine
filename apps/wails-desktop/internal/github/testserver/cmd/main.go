// Command github-mock serves captured GitHub responses on a local port.
//
//	go run ./apps/wails-desktop/internal/github/testserver/cmd
//
// Then point the desktop client (or any github.New call) at the printed URL:
//
//	TANGERINE_GITHUB_BASE_URL=http://127.0.0.1:9080
//	github.New(tokens, github.Options{BaseURL: "http://127.0.0.1:9080"})
package main

import (
	"flag"
	"log"
	"net/http"
	"path/filepath"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/github/testserver"
)

func main() {
	dir := flag.String("dir", filepath.Join("apps", "wails-desktop", "internal", "github", "testdata", "capture"), "capture directory")
	addr := flag.String("addr", "127.0.0.1:9080", "listen address")
	flag.Parse()

	replay, err := testserver.Load(*dir)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("GitHub mock on http://%s (%d captured pages); set TANGERINE_GITHUB_BASE_URL=http://%s", *addr, replay.Len(), *addr)
	if err := http.ListenAndServe(*addr, replay.Handler()); err != nil {
		log.Fatal(err)
	}
}
