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
