-- Queries for ingest runs and their progress rows. sqlc generates one Go
-- function per "-- name:" comment; the generated code lives in storegen/.

-- name: StartIngestRun :exec
INSERT INTO ingest_progress (viewer, relation, run_id, page, seen, started_at, finished_at, error)
VALUES (?, ?, ?, 0, 0, ?, NULL, NULL)
ON CONFLICT(viewer, relation) DO UPDATE SET
	run_id = excluded.run_id,
	page = 0,
	seen = 0,
	started_at = excluded.started_at,
	finished_at = NULL,
	error = NULL;

-- name: CurrentIngestRun :one
SELECT run_id, finished_at
FROM ingest_progress
WHERE viewer = ? AND relation = ?;

-- name: UpdateIngestPage :exec
UPDATE ingest_progress
SET page = ?, seen = seen + ?
WHERE viewer = ? AND relation = ? AND run_id = ?;

-- name: LastFinishedIngest :one
SELECT finished_at
FROM ingest_progress
WHERE viewer = ? AND relation = ?;

-- name: DeleteStaleRepoLinks :execresult
DELETE FROM repo_links
WHERE viewer = ? AND relation = ? AND run_id <> ?;

-- name: FinishIngestProgress :exec
UPDATE ingest_progress
SET finished_at = ?
WHERE viewer = ? AND relation = ? AND run_id = ?;

-- name: FailIngestRun :exec
UPDATE ingest_progress
SET error = ?
WHERE viewer = ? AND relation = ? AND run_id = ?;

-- name: ResumeIngestPage :one
SELECT page
FROM ingest_progress
WHERE viewer = ? AND relation = ? AND run_id = ?;

-- name: ListIngestRuns :many
SELECT relation, run_id, page, seen, started_at, finished_at, error
FROM ingest_progress
WHERE viewer = ?
ORDER BY relation;
