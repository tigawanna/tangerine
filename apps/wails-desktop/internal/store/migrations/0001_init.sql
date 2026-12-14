-- Tangerine's local store, applied as one migration (PRAGMA user_version = 1).
-- One file per migration: real SQL gets syntax highlighting, formatting and
-- diffs, instead of living inside a Go raw string. The loader splits on
-- semicolons (but not inside comments or strings), so terminate each
-- statement with one on its own line.

CREATE TABLE repos (
	id            INTEGER PRIMARY KEY, -- GitHub repo id
	node_id       TEXT NOT NULL,
	full_name     TEXT NOT NULL,
	owner         TEXT NOT NULL,
	name          TEXT NOT NULL,
	description   TEXT,
	html_url      TEXT NOT NULL,
	homepage      TEXT,
	language      TEXT,
	topics        TEXT NOT NULL DEFAULT '[]', -- JSON array
	stars         INTEGER NOT NULL DEFAULT 0,
	forks         INTEGER NOT NULL DEFAULT 0,
	private       INTEGER NOT NULL DEFAULT 0,
	fork          INTEGER NOT NULL DEFAULT 0,
	archived      INTEGER NOT NULL DEFAULT 0,
	default_branch TEXT NOT NULL DEFAULT '',
	license       TEXT,
	created_at    TEXT NOT NULL,
	updated_at    TEXT NOT NULL,
	pushed_at     TEXT,
	readme        TEXT,
	readme_etag   TEXT,
	-- pushed_at when the README was last fetched (differs: fetch again)
	enriched_pushed_at TEXT,
	enriched_at   TEXT,
	synced_at     TEXT NOT NULL
);

CREATE INDEX repos_full_name ON repos(full_name);

CREATE TABLE repo_links (
	viewer     TEXT NOT NULL, -- Tangerine user id (apps/api)
	repo_id    INTEGER NOT NULL,
	relation   TEXT NOT NULL CHECK (relation IN ('owner', 'star')),
	starred_at TEXT,
	run_id     TEXT NOT NULL, -- last crawl that saw it
	PRIMARY KEY (viewer, repo_id, relation)
);

CREATE INDEX repo_links_run ON repo_links(viewer, relation, run_id);

CREATE INDEX repo_links_repo ON repo_links(repo_id);

CREATE TABLE repo_embeddings (
	repo_id      INTEGER NOT NULL,
	model        TEXT NOT NULL,
	chunk        INTEGER NOT NULL DEFAULT 0, -- 0: the whole repo document
	content_hash TEXT NOT NULL,              -- of the text embedded
	embedding    F32_BLOB(768) NOT NULL,
	embedded_at  TEXT NOT NULL,
	PRIMARY KEY (repo_id, model, chunk)
);

CREATE TABLE sync_state (
	viewer      TEXT NOT NULL,
	relation    TEXT NOT NULL,
	run_id      TEXT NOT NULL,
	page        INTEGER NOT NULL DEFAULT 0, -- last page stored
	seen        INTEGER NOT NULL DEFAULT 0,
	started_at  TEXT NOT NULL,
	finished_at TEXT,
	error       TEXT,
	PRIMARY KEY (viewer, relation)
);
