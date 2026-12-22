# Store

Part of the Wails desktop app: shared rules in [`../../AGENTS.md`](../../AGENTS.md).

**Store** (this folder): `$XDG_DATA_HOME/Tangerine/tangerine.db`, migrations via goose (embedded `-- +goose Up` SQL, `goose_db_version`), queries via sqlc (`queries/*.sql` → `storegen/`). One `repos` row per GitHub repo, `repo_links (viewer, repo, 'owner'|'star')` for who has it, `repo_embeddings (repo, model, chunk)` with float32 vectors kept apart from the rows, `ingest_progress` per viewer + relation. The same liustack/sqlite engine backs the worker queue; its `ext/vec` extension (enabled with `vec.Option()` in `store.Open`) provides `vec_f32()` / `vec_distance_cosine()`, so at ~10k vectors a full scan for search is milliseconds. Regenerate the query code with `sqlc generate` from `apps/wails-desktop`; add a migration with `goose -dir internal/store/migrations create <name> sql`.
