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
