-- "sync" implied two-way reconciliation; this pipeline only imports GitHub
-- data into the local store. Rename the progress table to say what it holds.
-- Applies to fresh databases too: 0001 still creates sync_state first.

-- +goose Up
ALTER TABLE sync_state RENAME TO ingest_progress;
