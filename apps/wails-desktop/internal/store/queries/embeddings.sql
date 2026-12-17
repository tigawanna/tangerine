-- Queries for repo embeddings. The embedding column is a float32 BLOB; the
-- ext/vec extension's vec_f32(?) accepts a JSON array string and returns the
-- little-endian float32 bytes. sqlc types the argument as interface{} because
-- it cannot know the function's signature, so the store passes the JSON array.

-- name: EmbeddingHash :one
SELECT content_hash
FROM repo_embeddings
WHERE repo_id = ? AND model = ? AND chunk = 0;

-- name: SaveEmbedding :exec
INSERT INTO repo_embeddings (repo_id, model, chunk, content_hash, embedding, embedded_at)
VALUES (?, ?, ?, ?, vec_f32(?), ?)
ON CONFLICT(repo_id, model, chunk) DO UPDATE SET
	content_hash = excluded.content_hash,
	embedding = excluded.embedding,
	embedded_at = excluded.embedded_at;

-- name: DeleteRepoEmbeddings :exec
-- Every chunk of one repo's document for one model; re-embedding replaces
-- them all at once, so a shorter document cannot leave stale chunks behind.
DELETE FROM repo_embeddings
WHERE repo_id = ? AND model = ?;

-- name: EmbeddingModelSummaries :many
-- One row per model that has ever embedded something: the storage view.
SELECT model, count(*) AS embedding_count
FROM repo_embeddings
GROUP BY model
ORDER BY model;

-- name: CountEmbeddingRows :one
-- Total rows for a filter; '' means every model.
SELECT count(*)
FROM repo_embeddings
WHERE (? = '' OR model = ?);

-- name: ListEmbeddingRows :many
-- Paged rows with their repo name; '' means every model. embedding is the
-- raw little-endian float32 blob, decoded in Go.
SELECT
	re.repo_id,
	r.full_name,
	re.model,
	re.chunk,
	re.content_hash,
	re.embedded_at,
	length(re.embedding) AS embedding_bytes,
	re.embedding
FROM repo_embeddings re
JOIN repos r ON r.id = re.repo_id
WHERE (? = '' OR re.model = ?)
ORDER BY re.embedded_at DESC, re.repo_id, re.model
LIMIT ? OFFSET ?;

-- name: DeleteEmbeddingModelRows :execrows
-- Purges one model's vectors; the repos stay and can be re-embedded.
DELETE FROM repo_embeddings
WHERE model = ?;

-- name: RelatedRepos :many
-- The viewer's repos nearest to one repo in embedding space: owned or
-- starred, as long as the viewer has a link to them. The starred_at subquery
-- returns NULL for an owned-only repo (same trick RepoDetail uses), so the UI
-- can say which relation it is. vec_distance_cosine comes from ext/vec: 0 is
-- identical, 2 is opposite. The own join returns no rows when the repo has no
-- embedding yet, so the caller gets an empty list instead of a NULL distance.
-- A repo is embedded as several chunks: compare the viewed repo's first chunk
-- (its summary) with every candidate chunk and keep the best one per repo.
WITH nearest AS (
	SELECT re.repo_id,
		min(vec_distance_cosine(re.embedding, own.embedding)) AS distance
	FROM repo_embeddings re
	JOIN repo_embeddings own
		ON own.repo_id = sqlc.arg(repo_id) AND own.model = sqlc.arg(model) AND own.chunk = 0
	WHERE re.model = sqlc.arg(model) AND re.repo_id != sqlc.arg(repo_id)
		AND EXISTS (
			SELECT 1 FROM repo_links l
			WHERE l.repo_id = re.repo_id AND l.viewer = sqlc.arg(viewer)
		)
	GROUP BY re.repo_id
	ORDER BY distance
	LIMIT sqlc.arg(max_results)
)
SELECT
	r.id, r.full_name, r.description, r.html_url, r.language, r.topics,
	r.stars, r.forks, r.private, r.fork, r.archived, r.pushed_at,
	(SELECT l.starred_at FROM repo_links l
		WHERE l.repo_id = r.id AND l.viewer = sqlc.arg(viewer) AND l.relation = 'star') AS starred_at,
	(r.readme IS NOT NULL AND r.readme <> '') AS has_readme,
	n.distance
FROM nearest n
JOIN repos r ON r.id = n.repo_id
ORDER BY n.distance;

-- name: SearchRepos :many
-- Semantic search: the viewer's repos nearest to a query vector. relation ''
-- searches owned and starred; 'owner'/'star' narrows it.
-- Top-k first: the CTE ranks only (repo_id, distance) and keeps the best
-- max_results, so the wide repos columns and the starred_at subquery are read
-- for those rows alone, not for every candidate. EXISTS keeps a repo linked
-- by both relations to one row.
-- query_vector is ext/vec's little-endian float32 blob (the format the
-- embedding column already has), so no JSON is parsed per query.
-- vec_distance_cosine comes from ext/vec: 0 is identical, 2 is opposite.
-- A repo has one row per document chunk: min() keeps its best-matching chunk,
-- so a long README is searchable past its first 512 tokens and one repo still
-- appears once.
WITH nearest AS (
	SELECT re.repo_id,
		min(vec_distance_cosine(re.embedding, CAST(sqlc.arg(query_vector) AS BLOB))) AS distance
	FROM repo_embeddings re
	WHERE re.model = sqlc.arg(model)
		AND EXISTS (
			SELECT 1 FROM repo_links l
			WHERE l.repo_id = re.repo_id AND l.viewer = sqlc.arg(viewer)
				AND (sqlc.arg(relation) = '' OR l.relation = sqlc.arg(relation))
		)
	GROUP BY re.repo_id
	ORDER BY distance
	LIMIT sqlc.arg(max_results)
)
SELECT
	r.id, r.full_name, r.description, r.html_url, r.language, r.topics,
	r.stars, r.forks, r.private, r.fork, r.archived, r.pushed_at,
	(SELECT l.starred_at FROM repo_links l
		WHERE l.repo_id = r.id AND l.viewer = sqlc.arg(viewer) AND l.relation = 'star') AS starred_at,
	(r.readme IS NOT NULL AND r.readme <> '') AS has_readme,
	n.distance
FROM nearest n
JOIN repos r ON r.id = n.repo_id
ORDER BY n.distance;
