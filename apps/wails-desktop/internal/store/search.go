package store

import (
	"context"
	"database/sql"
	"strings"
	"unicode"
)

// searchReposText is hand-written SQL instead of a queries/*.sql entry: sqlc's
// SQLite parser does not model FTS5 virtual tables, so it cannot type
// repo_search MATCH or bm25(). The index itself is a normal goose migration.
//
// bm25 weights follow the column order in 0002_search.sql: a name match beats
// a README one. rank is negative, lower (more negative) is better.
const searchReposText = `
SELECT
	r.id, r.full_name, r.description, r.html_url, r.language, r.topics,
	r.stars, r.forks, r.private, r.fork, r.archived, r.pushed_at,
	(SELECT l.starred_at FROM repo_links l
		WHERE l.repo_id = r.id AND l.viewer = ? AND l.relation = 'star') AS starred_at,
	(r.readme IS NOT NULL AND r.readme <> '') AS has_readme
FROM repo_search
JOIN repos r ON r.id = repo_search.rowid
WHERE repo_search MATCH ?
	AND EXISTS (
		SELECT 1 FROM repo_links l
		WHERE l.repo_id = r.id AND l.viewer = ? AND (? = '' OR l.relation = ?)
	)
ORDER BY bm25(repo_search, 10.0, 4.0, 2.0, 3.0, 1.0), r.stars DESC, r.full_name
LIMIT ?`

// SearchReposText matches viewer's repos by the words in query against the
// full-text index of their name, description, language, topics and README. It
// needs no embedding model, so it is both the first (fast) phase of search and
// the whole answer when nothing has been embedded yet. rel "" searches owned
// and starred; Owner or Star narrows it.
func (s *Store) SearchReposText(ctx context.Context, viewer string, rel Relation, query string, limit int) ([]SearchedRepo, error) {
	return s.searchReposText(ctx, viewer, rel, ftsQuery(query), limit)
}

// SearchReposTextAll is SearchReposText where every word must match (prefix
// terms joined by AND). A sentence-style query then usually finds nothing
// rather than loose partial matches, which is what makes it safe to fuse
// with semantic hits: it speaks up for names and keywords and stays quiet
// otherwise (local-rag-evals SPEC.md).
func (s *Store) SearchReposTextAll(ctx context.Context, viewer string, rel Relation, query string, limit int) ([]SearchedRepo, error) {
	return s.searchReposText(ctx, viewer, rel, strings.ReplaceAll(ftsQuery(query), " OR ", " AND "), limit)
}

func (s *Store) searchReposText(ctx context.Context, viewer string, rel Relation, match string, limit int) ([]SearchedRepo, error) {
	if match == "" {
		// Punctuation only: FTS5 rejects an empty MATCH, and there is nothing
		// to look for anyway.
		return []SearchedRepo{}, nil
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > MaxSearchRepos {
		limit = MaxSearchRepos
	}
	rows, err := s.db.QueryContext(ctx, searchReposText,
		viewer, match, viewer, string(rel), string(rel), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SearchedRepo, 0, limit)
	for rows.Next() {
		var (
			id                    int64
			fullName, htmlURL     string
			topics                string
			description, language sql.NullString
			pushedAt, starredAt   sql.NullString
			stars, forks          int64
			private, fork         int64
			archived              int64
			hasReadme             any
		)
		if err := rows.Scan(&id, &fullName, &description, &htmlURL, &language, &topics,
			&stars, &forks, &private, &fork, &archived, &pushedAt, &starredAt, &hasReadme); err != nil {
			return nil, err
		}
		out = append(out, SearchedRepo{
			Repo: listedRepo(id, fullName, description, htmlURL, language, topics,
				stars, forks, private, fork, archived, pushedAt, starredAt, hasReadme, false, false),
			Match: SearchMatchText,
		})
	}
	return out, rows.Err()
}

// ftsQuery turns free text into an FTS5 expression: every word becomes a
// quoted prefix term, joined with OR so one unmatched word does not hide the
// rest (bm25 still ranks docs matching more, rarer words first). Quoting makes
// FTS5 read operators like AND or NOT as literal words. It returns "" when the
// input has no letters or digits.
func ftsQuery(text string) string {
	words := strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	terms := make([]string, 0, len(words))
	for _, word := range words {
		terms = append(terms, `"`+word+`"*`)
	}
	return strings.Join(terms, " OR ")
}
