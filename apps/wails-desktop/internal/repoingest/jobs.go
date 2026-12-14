package repoingest

import (
	"fmt"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store"
)

// CrawlPageJob fetches one page of a crawl.
type CrawlPageJob struct {
	Viewer   string         `json:"viewer"`
	Relation store.Relation `json:"relation"`
	RunID    string         `json:"runId"`
	Page     int            `json:"page"`
}

func (j CrawlPageJob) dedupKey() string {
	return fmt.Sprintf("%s:%s:%s:%s:%d", KindList, j.Viewer, j.Relation, j.RunID, j.Page)
}

// SingleRepoJob works on one repo.
type SingleRepoJob struct {
	RunID  string `json:"runId,omitempty"`
	RepoID int64  `json:"repoId"`
}

// LatestRefreshJob is one page of a "latest" refresh: the newest changes of a
// relation since a full crawl finished. It never prunes.
type LatestRefreshJob struct {
	Viewer    string         `json:"viewer"`
	Relation  store.Relation `json:"relation"`
	Since     string         `json:"since"` // RFC3339, when the last full crawl finished
	RefreshID string         `json:"refreshId"`
	Page      int            `json:"page"`
}

func (j LatestRefreshJob) dedupKey() string {
	return fmt.Sprintf("%s:%s:%s:%s:%d", KindLatest, j.Viewer, j.Relation, j.RefreshID, j.Page)
}

// maxLatestPages bounds a refresh if GitHub keeps returning full pages.
const maxLatestPages = 20
