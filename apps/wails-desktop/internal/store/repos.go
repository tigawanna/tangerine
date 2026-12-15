package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/github"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store/storegen"
)

// EnrichTarget is what the README fetch needs about a repo.
type EnrichTarget struct {
	ID         int64
	FullName   string
	ReadmeETag string
	PushedAt   *string
}

// ErrNoRepo means the repo was pruned before its job ran.
var ErrNoRepo = errors.New("store: repo not found")

// EnrichTarget loads repo id for a README fetch.
func (s *Store) EnrichTarget(ctx context.Context, id int64) (EnrichTarget, error) {
	row, err := s.q.EnrichTarget(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return EnrichTarget{}, ErrNoRepo
	}
	t := EnrichTarget{ID: row.ID, FullName: row.FullName, ReadmeETag: row.ReadmeEtag.String}
	if row.PushedAt.Valid {
		t.PushedAt = &row.PushedAt.String
	}
	return t, err
}

// SaveReadme records a README fetch. When readme.NotModified the stored text
// stays; when readme.Missing it is cleared.
func (s *Store) SaveReadme(ctx context.Context, id int64, readme github.Readme, pushedAt *string) error {
	if readme.NotModified {
		return s.q.TouchReadme(ctx, storegen.TouchReadmeParams{
			EnrichedAt:       nullString(now()),
			EnrichedPushedAt: nullStringPtr(pushedAt),
			ID:               id,
		})
	}
	var text, etag sql.NullString
	if !readme.Missing {
		text, etag = nullString(readme.Text), nullString(readme.ETag)
	}
	return s.q.SaveReadme(ctx, storegen.SaveReadmeParams{
		Readme:           text,
		ReadmeEtag:       etag,
		EnrichedAt:       nullString(now()),
		EnrichedPushedAt: nullStringPtr(pushedAt),
		ID:               id,
	})
}

// RepoCounts is how much of viewer's library is stored.
type RepoCounts struct {
	Owned    int `json:"owned"`
	Starred  int `json:"starred"`
	Repos    int `json:"repos"`
	Enriched int `json:"enriched"`
	Embedded int `json:"embedded"`
}

// RepoCounts tallies viewer's library; embedded counts model's vectors.
func (s *Store) RepoCounts(ctx context.Context, viewer, model string) (RepoCounts, error) {
	row, err := s.q.RepoCounts(ctx, storegen.RepoCountsParams{ViewerID: viewer, EmbeddingModel: model})
	return RepoCounts{
		Owned:    int(row.Owned),
		Starred:  int(row.Starred),
		Repos:    int(row.Repos),
		Enriched: int(row.Enriched),
		Embedded: int(row.Embedded),
	}, err
}

// ListedRepo is one stored repo for the WebView's owned/starred lists.
type ListedRepo struct {
	ID          int64    `json:"id"`
	FullName    string   `json:"fullName"`
	Description *string  `json:"description"`
	HTMLURL     string   `json:"htmlUrl"`
	Language    *string  `json:"language"`
	Topics      []string `json:"topics"`
	Stars       int      `json:"stars"`
	Forks       int      `json:"forks"`
	Private     bool     `json:"private"`
	Fork        bool     `json:"fork"`
	Archived    bool     `json:"archived"`
	PushedAt    *string  `json:"pushedAt"`
	StarredAt   *string  `json:"starredAt"`
	HasReadme   bool     `json:"hasReadme"`
	// ViewerStarred/ViewerOwns drive the card's star/delete actions: they
	// come from the viewer's other repo_links rows, not the list's relation.
	ViewerStarred bool `json:"viewerStarred"`
	ViewerOwns    bool `json:"viewerOwns"`
}

// ListRepos returns viewer's repos linked by rel: newest first for Owner and
// Star, alphabetical by full name for anything else. It reads only the local
// store: no GitHub request, so the WebView can page through the library
// freely. limit is capped at 500.
func (s *Store) ListRepos(ctx context.Context, viewer string, rel Relation, limit, offset int) ([]ListedRepo, error) {
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	// The relation picks one of three generated queries: each has its sort
	// column in the SQL, instead of building an ORDER BY string in Go.
	switch rel {
	case Owner:
		rows, err := s.q.ListReposOwned(ctx, storegen.ListReposOwnedParams{
			Viewer: viewer, Relation: string(rel), Limit: int64(limit), Offset: int64(offset),
		})
		if err != nil {
			return nil, err
		}
		out := make([]ListedRepo, 0, len(rows))
		for _, row := range rows {
			out = append(out, listedRepo(row.ID, row.FullName, row.Description, row.HtmlUrl,
				row.Language, row.Topics, row.Stars, row.Forks, row.Private, row.Fork,
				row.Archived, row.PushedAt, row.StarredAt, row.HasReadme, row.ViewerStarred, row.ViewerOwns))
		}
		return out, nil
	case Star:
		rows, err := s.q.ListReposStarred(ctx, storegen.ListReposStarredParams{
			Viewer: viewer, Relation: string(rel), Limit: int64(limit), Offset: int64(offset),
		})
		if err != nil {
			return nil, err
		}
		out := make([]ListedRepo, 0, len(rows))
		for _, row := range rows {
			out = append(out, listedRepo(row.ID, row.FullName, row.Description, row.HtmlUrl,
				row.Language, row.Topics, row.Stars, row.Forks, row.Private, row.Fork,
				row.Archived, row.PushedAt, row.StarredAt, row.HasReadme, row.ViewerStarred, row.ViewerOwns))
		}
		return out, nil
	default:
		// Not a single-repo lookup despite the name: ListReposByFullName is
		// :many and returns every repo linked to viewer by rel, sorted by
		// full name, one page at a time.
		rows, err := s.q.ListReposByFullName(ctx, storegen.ListReposByFullNameParams{
			Viewer: viewer, Relation: string(rel), Limit: int64(limit), Offset: int64(offset),
		})
		if err != nil {
			return nil, err
		}
		out := make([]ListedRepo, 0, len(rows))
		for _, row := range rows {
			out = append(out, listedRepo(row.ID, row.FullName, row.Description, row.HtmlUrl,
				row.Language, row.Topics, row.Stars, row.Forks, row.Private, row.Fork,
				row.Archived, row.PushedAt, row.StarredAt, row.HasReadme, row.ViewerStarred, row.ViewerOwns))
		}
		return out, nil
	}
}

// listedRepo converts one generated row (the three list queries have the same
// columns under different struct names) to the WebView type.
func listedRepo(id int64, fullName string, description sql.NullString, htmlURL string,
	language sql.NullString, topics string, stars, forks, private, fork, archived int64,
	pushedAt, starredAt sql.NullString, hasReadme any, viewerStarred, viewerOwns bool,
) ListedRepo {
	item := ListedRepo{
		ID:            id,
		FullName:      fullName,
		HTMLURL:       htmlURL,
		Stars:         int(stars),
		Forks:         int(forks),
		Private:       private != 0,
		Fork:          fork != 0,
		Archived:      archived != 0,
		HasReadme:     truthy(hasReadme),
		ViewerStarred: viewerStarred,
		ViewerOwns:    viewerOwns,
	}
	if description.Valid {
		item.Description = &description.String
	}
	if language.Valid {
		item.Language = &language.String
	}
	if pushedAt.Valid {
		item.PushedAt = &pushedAt.String
	}
	if starredAt.Valid {
		item.StarredAt = &starredAt.String
	}
	_ = json.Unmarshal([]byte(topics), &item.Topics)
	return item
}

// truthy converts SQLite's boolean expression result: this driver returns an
// integer, but database/sql leaves the Go type up to the driver.
func truthy(v any) bool {
	switch value := v.(type) {
	case int64:
		return value != 0
	case bool:
		return value
	default:
		return false
	}
}

// RepoDetail is one stored repo with everything its detail page shows.
type RepoDetail struct {
	ID            int64    `json:"id"`
	FullName      string   `json:"fullName"`
	Description   *string  `json:"description"`
	HTMLURL       string   `json:"htmlUrl"`
	Homepage      *string  `json:"homepage"`
	Language      *string  `json:"language"`
	Topics        []string `json:"topics"`
	Stars         int      `json:"stars"`
	Forks         int      `json:"forks"`
	Private       bool     `json:"private"`
	Fork          bool     `json:"fork"`
	Archived      bool     `json:"archived"`
	License       *string  `json:"license"`
	DefaultBranch string   `json:"defaultBranch"`
	CreatedAt     string   `json:"createdAt"`
	UpdatedAt     string   `json:"updatedAt"`
	PushedAt      *string  `json:"pushedAt"`
	StarredAt     *string  `json:"starredAt"`
	HasReadme     bool     `json:"hasReadme"`
	// ViewerOwns drives the options dialog's edit/delete actions.
	ViewerOwns bool `json:"viewerOwns"`
	// Readme is the full markdown text, nil when GitHub had none.
	Readme *string `json:"readme"`
}

// RepoDetail returns one repo linked to viewer, README included. ErrNoRepo
// when fullName is not in viewer's library (pruned since, or another viewer's).
func (s *Store) RepoDetail(ctx context.Context, viewer string, fullName string) (RepoDetail, error) {
	row, err := s.q.RepoDetail(ctx, storegen.RepoDetailParams{Viewer: viewer, FullName: fullName})
	if errors.Is(err, sql.ErrNoRows) {
		return RepoDetail{}, ErrNoRepo
	}
	if err != nil {
		return RepoDetail{}, err
	}
	detail := RepoDetail{
		ID:            row.ID,
		FullName:      row.FullName,
		HTMLURL:       row.HtmlUrl,
		Stars:         int(row.Stars),
		Forks:         int(row.Forks),
		Private:       row.Private != 0,
		Fork:          row.Fork != 0,
		Archived:      row.Archived != 0,
		DefaultBranch: row.DefaultBranch,
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
		ViewerOwns:    row.ViewerOwns,
	}
	_ = json.Unmarshal([]byte(row.Topics), &detail.Topics)
	if detail.Topics == nil {
		detail.Topics = []string{}
	}
	if row.Description.Valid {
		detail.Description = &row.Description.String
	}
	if row.Homepage.Valid {
		detail.Homepage = &row.Homepage.String
	}
	if row.Language.Valid {
		detail.Language = &row.Language.String
	}
	if row.License.Valid {
		detail.License = &row.License.String
	}
	if row.PushedAt.Valid {
		detail.PushedAt = &row.PushedAt.String
	}
	if row.StarredAt.Valid {
		detail.StarredAt = &row.StarredAt.String
	}
	if row.Readme.Valid && row.Readme.String != "" {
		detail.HasReadme = true
		detail.Readme = &row.Readme.String
	}
	return detail, nil
}

// SetRepoStarred mirrors a star toggle the viewer just did on GitHub: it writes
// (or removes) the star link locally so lists and counts agree until the next
// crawl reconciles them. ErrNoRepo when fullName was pruned or never ingested.
func (s *Store) SetRepoStarred(ctx context.Context, viewer, fullName string, starred bool) error {
	id, err := s.q.RepoIDByFullName(ctx, fullName)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoRepo
	}
	if err != nil {
		return err
	}
	if starred {
		return s.q.UpsertManualStarLink(ctx, storegen.UpsertManualStarLinkParams{
			Viewer:    viewer,
			RepoID:    id,
			StarredAt: nullString(now()),
		})
	}
	return s.q.DeleteStarLink(ctx, storegen.DeleteStarLinkParams{Viewer: viewer, RepoID: id})
}

// DeleteRepo removes a repo and everything attached to it (links in every
// viewer, embeddings, the row) after it was deleted on GitHub. Already-gone is
// fine: the caller deleted it for good either way.
func (s *Store) DeleteRepo(ctx context.Context, fullName string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	q := s.q.WithTx(tx)
	id, err := q.RepoIDByFullName(ctx, fullName)
	if errors.Is(err, sql.ErrNoRows) {
		return tx.Commit()
	}
	if err != nil {
		return err
	}
	if err := q.DeleteRepoEmbeddingsByID(ctx, id); err != nil {
		return err
	}
	if err := q.DeleteRepoLinksByID(ctx, id); err != nil {
		return err
	}
	if err := q.DeleteRepoByID(ctx, id); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateRepoMeta mirrors a description/homepage/topics edit made on GitHub.
// Empty strings become NULL (GitHub cleared the field).
func (s *Store) UpdateRepoMeta(ctx context.Context, fullName, description, homepage string, topics []string) error {
	encoded, err := json.Marshal(nonNil(topics))
	if err != nil {
		return err
	}
	var descriptionValue, homepageValue sql.NullString
	if description != "" {
		descriptionValue = nullString(description)
	}
	if homepage != "" {
		homepageValue = nullString(homepage)
	}
	return s.q.UpdateRepoMeta(ctx, storegen.UpdateRepoMetaParams{
		Description: descriptionValue,
		Homepage:    homepageValue,
		Topics:      string(encoded),
		FullName:    fullName,
	})
}

// UpdateRepoPrivate mirrors a visibility change made on GitHub.
func (s *Store) UpdateRepoPrivate(ctx context.Context, fullName string, private bool) error {
	return s.q.UpdateRepoPrivate(ctx, storegen.UpdateRepoPrivateParams{
		Private:  int64(boolInt(private)),
		FullName: fullName,
	})
}
