# SQLite consolidation (one engine) + goose + sqlc

Notes for agents working on Go desktop apps that ship a single binary. The worked
example is `apps/wails-desktop`, but the steps apply to any app with several
`database/sql` SQLite drivers.

## 1. Measure before choosing an engine

A desktop binary hides its dependencies: a driver can embed a whole native
library. Inventory and measure first.

```bash
# What is actually linked?
go version -m bin/tangerine

# Where does the file size live? NOBITS (.bss) does not count.
readelf -SW bin/tangerine

# Per-symbol sizes need symbols, so build once without -w -s:
go build -tags production,gtk3 -trimpath -buildvcs=false -o /tmp/app-unstripped
go tool nm -size -sort size /tmp/app-unstripped | head -30

# What does a driver bring along?
find "$(go env GOMODCACHE)/github.com/<org>/<driver>@<ver>" -type f -size +1M
```

Real numbers from this app (Linux amd64, stripped, 42,158,920 bytes):

| Section | Size | Cause |
|---|---:|---|
| `.rodata` | 22.33 MB | 20.67 MB embedded Turso `libturso_sync_sdk_kit.so` |
| `.text` | 10.64 MB | Go code: stdlib ~6.2, liustack/sqlite ~4.6, Wails ~0.7 |
| `.gopclntab` | 7.06 MB | function metadata, scales with code |
| `.go.type` | 1.47 MB | type metadata |

Two complete SQLite engines (Turso for the store, liustack/sqlite for the worker
queue) were the reason this app was 40 MB instead of ~15 MB.

## 2. Check the survivor can do everything

Before dropping an engine, check every capability, not just "it runs SQL":

- **Vectors.** Turso has `vector32()` / `vector_distance_cos()` built in.
  liustack/sqlite has them in `ext/vec` (enabled with `vec.Option()`):
  `vec_f32`, `vec_to_json`, `vec_length`, `vec_normalize`, `vec_distance_l2`,
  `vec_distance_l1`, `vec_distance_cosine`, `vec_dot`. Vectors are little-endian
  float32 BLOBs; JSON arrays are accepted as arguments.
- **Full-text search.** liustack/sqlite has FTS5, R*Tree, math functions and
  `median`/`percentile` built in. Verify with a real query, not just docs:
  `CREATE VIRTUAL TABLE docs USING fts5(body)`, then `MATCH 'term'` and `bm25(docs)`.
- **Other consumers.** Here the queue package (`.../queue`) requires
  liustack/sqlite, which made liustack the obvious survivor. If Turso were the
  survivor, the queue would need replacing.

## 3. Swap the driver

```go
// before: sql.Open("turso", path)
sqlDB, err := sqlite.Open(path, vec.Option())
```

Then:

1. Replace driver-specific SQL functions in the query files (`vector32(?)` →
   `vec_f32(?)`, `vector_distance_cos` → `vec_distance_cosine`).
2. Change goose's dialect if it was driver-specific (`DialectTurso` →
   `DialectSQLite3`).
3. `go mod tidy`; the old driver and its platform libs disappear from `go.mod`.
4. Keep a test that exercises the real capability: insert an embedding, then
   `SELECT vec_distance_cosine(embedding, vec_f32(?))` and assert 0 against itself.

Result here: 42,158,920 → 21,374,664 bytes (−19.63 MiB, −46.6%).

## goose: embedded migrations

```go
//go:embed migrations/*.sql
var migrationsFS embed.FS

func migrate(ctx context.Context, db *sql.DB) error {
	dir, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, dir)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}
```

- Migration files are plain SQL with annotations:

  ```sql
  -- +goose Up
  CREATE TABLE repos (id INTEGER PRIMARY KEY);

  -- +goose Down
  DROP TABLE repos;
  ```

- Run migrations on the raw `*sql.DB` before wrapping it for queries.
- `Provider` has no `Close` you should call: `provider.Close()` closes the
  underlying database.
- **Avoid the literal `-- +goose` inside ordinary comments.** goose treats any
  comment line containing it as an annotation and fails with `invalid annotation`.
- **Pre-release: squash, don't alter.** While there is no installed base, edit
  `0001_init.sql` to the final schema and delete dev databases rather than adding
  `ALTER TABLE` migrations. If a database must survive, add a new migration instead
  and mark already-applied versions in `goose_db_version` (legacy adoption), or keep
  `PRAGMA user_version` mirrored as a downgrade guard.
- CLI helpers: `goose -dir internal/store/migrations create <name> sql`,
  `goose -dir internal/store/migrations sqlite3 app.db status|up|down`.

## sqlc: typed queries

`sqlc.yaml`:

```yaml
version: "2"
sql:
  - engine: "sqlite"
    schema: "internal/store/migrations"   # sqlc reads goose annotations
    queries: "internal/store/queries"
    gen:
      go:
        package: "storegen"
        out: "internal/store/storegen"
        emit_empty_slices: true
```

Query files use `-- name: FunctionName :one|:many|:exec|:execresult`, then
`sqlc generate`. Commit the generated package and never edit it: it contains SQL
constants in Go because that is what `database/sql` executes at runtime. The
`.sql` files are the source of truth.

Gotchas hit in practice:

- **Unknown SQL functions** (`vector32`, `vec_f32`) are typed as `interface{}`
  parameters. Pass the value the function expects (here, the JSON array string).
- **Correlated subqueries**: qualify columns (`repo_links.viewer = ?`). Bare
  names give `column reference "viewer" is ambiguous`.
- **Repeated parameters**: use `sqlc.arg(viewer_id)` so one Go field is reused.
  sqlc then emits numbered placeholders (`?1`, `?2`); SQLite supports them, but
  pin it with a test. `sqlc.narg()` is for optional filters.
- **Boolean expressions** such as `(readme IS NOT NULL AND readme <> '')` can come
  back as `interface{}`; convert at the boundary (`int64` or `bool` depending on
  the driver).
- **Nullable columns** become `sql.NullString` etc.; fill them with
  `sql.NullString{String: v, Valid: true}`.
- **`:execresult`** when you need `RowsAffected()`; `:exec` discards it.
- **Transactions**: `q.WithTx(tx)` returns the same methods bound to a `*sql.Tx`.
- **Dynamic SQL** (e.g. `ORDER BY` chosen at runtime) does not fit sqlc well.
  Prefer one typed query per variant over building SQL strings in Go.

## Checklist

- [ ] Baseline binary measured and section breakdown recorded.
- [ ] Every capability of the dropped driver checked on the survivor.
- [ ] Driver-specific functions rewritten in `.sql`, not in Go.
- [ ] Old driver removed with `go mod tidy`.
- [ ] Migrations squashed while pre-release; dev database deleted/moved aside.
- [ ] `sqlc generate` clean; generated package committed.
- [ ] Tests cover vectors, FTS, and any driver-specific placeholder behavior.
- [ ] Rebuilt binary measured; size change reported.
