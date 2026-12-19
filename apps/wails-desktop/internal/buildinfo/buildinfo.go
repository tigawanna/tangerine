// Package buildinfo holds facts about the running build that several packages
// need, without importing main.
package buildinfo

// Name is the product name shown in windows and logs.
const Name = "Tangerine"

// Version is the running release, without the "desktop-v" tag prefix. The
// release workflow sets it with
//
//	-ldflags "-X github.com/tigawanna/tangerine/apps/wails-desktop/internal/buildinfo.Version=0.1.3"
//
// Local and dev builds keep 0.0.0, which the releases service treats as a
// development build (no update offered).
var Version = "0.0.0"
