-- Queries for repos and the links between a viewer and a repo.

-- name: UpsertRepo :exec
INSERT INTO repos (id, node_id, full_name, owner, name, description, html_url, homepage,
	language, topics, stars, forks, private, fork, archived, default_branch, license,
	created_at, updated_at, pushed_at, synced_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
	node_id = excluded.node_id,
	full_name = excluded.full_name,
	owner = excluded.owner,
	name = excluded.name,
	description = excluded.description,
	html_url = excluded.html_url,
	homepage = excluded.homepage,
	language = excluded.language,
	topics = excluded.topics,
	stars = excluded.stars,
	forks = excluded.forks,
	private = excluded.private,
	fork = excluded.fork,
	archived = excluded.archived,
	default_branch = excluded.default_branch,
	license = excluded.license,
	created_at = excluded.created_at,
	updated_at = excluded.updated_at,
	pushed_at = excluded.pushed_at,
	synced_at = excluded.synced_at;

-- name: UpsertRepoLink :exec
INSERT INTO repo_links (viewer, repo_id, relation, starred_at, run_id)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(viewer, repo_id, relation) DO UPDATE SET
	starred_at = excluded.starred_at,
	run_id = excluded.run_id;

-- name: RepoEnrichState :one
SELECT enriched_at, enriched_pushed_at
FROM repos
WHERE id = ?;

-- name: DeleteUnlinkedRepoEmbeddings :exec
DELETE FROM repo_embeddings
WHERE repo_id IN (SELECT id FROM repos WHERE id NOT IN (SELECT repo_id FROM repo_links));

-- name: DeleteUnlinkedRepos :exec
DELETE FROM repos
WHERE id NOT IN (SELECT repo_id FROM repo_links);

-- name: EnrichTarget :one
SELECT id, full_name, readme_etag, pushed_at
FROM repos
WHERE id = ?;

-- name: TouchReadme :exec
UPDATE repos
SET enriched_at = ?, enriched_pushed_at = ?
WHERE id = ?;

-- name: SaveReadme :exec
UPDATE repos
SET readme = ?, readme_etag = ?, enriched_at = ?, enriched_pushed_at = ?
WHERE id = ?;

-- name: RepoDocument :one
SELECT full_name, description, language, topics, readme
FROM repos
WHERE id = ?;

-- name: ReposWithoutEmbedding :many
SELECT id
FROM repos
WHERE id NOT IN (
	SELECT repo_id FROM repo_embeddings WHERE model = ? AND chunk = 0
)
ORDER BY id;

-- name: RepoCounts :one
SELECT
	(SELECT count(*) FROM repo_links WHERE repo_links.viewer = sqlc.arg(viewer_id) AND relation = 'owner') AS owned,
	(SELECT count(*) FROM repo_links WHERE repo_links.viewer = sqlc.arg(viewer_id) AND relation = 'star') AS starred,
	(SELECT count(DISTINCT repo_id) FROM repo_links WHERE repo_links.viewer = sqlc.arg(viewer_id)) AS repos,
	(SELECT count(*) FROM repos WHERE enriched_at IS NOT NULL
		AND id IN (SELECT repo_id FROM repo_links WHERE repo_links.viewer = sqlc.arg(viewer_id))) AS enriched,
	(SELECT count(*) FROM repo_embeddings WHERE repo_embeddings.model = sqlc.arg(embedding_model) AND chunk = 0
		AND repo_id IN (SELECT repo_id FROM repo_links WHERE repo_links.viewer = sqlc.arg(viewer_id))) AS embedded;

-- Three list variants instead of a dynamic ORDER BY: the relation picks the
-- query, so the sort column is part of the SQL sqlc type-checks.
-- viewer_starred/viewer_owns come from the viewer's other link rows: the card
-- uses them to show star/delete actions, and they stay correct when a repo is
-- both owned and starred.
-- name: ListReposOwned :many
SELECT r.id, r.full_name, r.description, r.html_url, r.language, r.topics,
	r.stars, r.forks, r.private, r.fork, r.archived, r.pushed_at,
	l.starred_at, (r.readme IS NOT NULL AND r.readme <> '') AS has_readme,
	EXISTS (SELECT 1 FROM repo_links s WHERE s.repo_id = r.id AND s.viewer = l.viewer AND s.relation = 'star') AS viewer_starred,
	EXISTS (SELECT 1 FROM repo_links s WHERE s.repo_id = r.id AND s.viewer = l.viewer AND s.relation = 'owner') AS viewer_owns
FROM repo_links l
JOIN repos r ON r.id = l.repo_id
WHERE l.viewer = ? AND l.relation = ?
ORDER BY coalesce(r.pushed_at, r.updated_at, r.created_at) DESC, r.full_name
LIMIT ? OFFSET ?;

-- name: ListReposStarred :many
SELECT r.id, r.full_name, r.description, r.html_url, r.language, r.topics,
	r.stars, r.forks, r.private, r.fork, r.archived, r.pushed_at,
	l.starred_at, (r.readme IS NOT NULL AND r.readme <> '') AS has_readme,
	EXISTS (SELECT 1 FROM repo_links s WHERE s.repo_id = r.id AND s.viewer = l.viewer AND s.relation = 'star') AS viewer_starred,
	EXISTS (SELECT 1 FROM repo_links s WHERE s.repo_id = r.id AND s.viewer = l.viewer AND s.relation = 'owner') AS viewer_owns
FROM repo_links l
JOIN repos r ON r.id = l.repo_id
WHERE l.viewer = ? AND l.relation = ?
ORDER BY coalesce(l.starred_at, r.pushed_at, r.created_at) DESC, r.full_name
LIMIT ? OFFSET ?;

-- ByFullName is the sort order, not a lookup: this returns every repo linked
-- to viewer by the relation, not one repo matched on its full name.
-- name: ListReposByFullName :many
SELECT r.id, r.full_name, r.description, r.html_url, r.language, r.topics,
	r.stars, r.forks, r.private, r.fork, r.archived, r.pushed_at,
	l.starred_at, (r.readme IS NOT NULL AND r.readme <> '') AS has_readme,
	EXISTS (SELECT 1 FROM repo_links s WHERE s.repo_id = r.id AND s.viewer = l.viewer AND s.relation = 'star') AS viewer_starred,
	EXISTS (SELECT 1 FROM repo_links s WHERE s.repo_id = r.id AND s.viewer = l.viewer AND s.relation = 'owner') AS viewer_owns
FROM repo_links l
JOIN repos r ON r.id = l.repo_id
WHERE l.viewer = ? AND l.relation = ?
ORDER BY r.full_name
LIMIT ? OFFSET ?;

-- name: RepoDetail :one
-- Everything the detail page shows for one stored repo, including the README.
-- The starred_at subquery keeps the row single even when viewer both owns and
-- starred the repo (two repo_links rows).
SELECT
	r.id, r.full_name, r.description, r.html_url, r.homepage, r.language,
	r.topics, r.stars, r.forks, r.private, r.fork, r.archived,
	r.license, r.default_branch, r.created_at, r.updated_at, r.pushed_at,
	r.readme,
	(SELECT l.starred_at FROM repo_links l
		WHERE l.repo_id = r.id AND l.viewer = sqlc.arg(viewer) AND l.relation = 'star') AS starred_at,
	EXISTS (SELECT 1 FROM repo_links l
		WHERE l.repo_id = r.id AND l.viewer = sqlc.arg(viewer) AND l.relation = 'owner') AS viewer_owns
FROM repos r
WHERE r.full_name = sqlc.arg(full_name)
	AND EXISTS (SELECT 1 FROM repo_links l WHERE l.repo_id = r.id AND l.viewer = sqlc.arg(viewer));

-- name: UpdateRepoMeta :exec
-- Mirrors a description/homepage/topics edit made on GitHub.
UPDATE repos SET description = ?, homepage = ?, topics = ? WHERE full_name = ?;

-- name: UpdateRepoPrivate :exec
-- Mirrors a visibility change made on GitHub.
UPDATE repos SET private = ? WHERE full_name = ?;

-- name: RepoIDByFullName :one
SELECT id FROM repos WHERE full_name = ?;

-- name: UpsertManualStarLink :exec
-- Mirrors a star/unstar the user just did on GitHub. run_id 'manual' is not a
-- crawl, so the next full crawl of the star relation reconciles (or prunes) it.
INSERT INTO repo_links (viewer, repo_id, relation, starred_at, run_id)
VALUES (?, ?, 'star', ?, 'manual')
ON CONFLICT(viewer, repo_id, relation) DO UPDATE SET
	starred_at = excluded.starred_at,
	run_id = excluded.run_id;

-- name: DeleteStarLink :exec
DELETE FROM repo_links
WHERE viewer = ? AND repo_id = ? AND relation = 'star';

-- name: DeleteRepoEmbeddingsByID :exec
DELETE FROM repo_embeddings WHERE repo_id = ?;

-- name: DeleteRepoLinksByID :exec
DELETE FROM repo_links WHERE repo_id = ?;

-- name: DeleteRepoByID :exec
DELETE FROM repos WHERE id = ?;
