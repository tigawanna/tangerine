-- Full-text search over the repos table.
-- FTS5 is SQLite's own inverted index: it tokenizes the text once at write
-- time, so a query is a term lookup instead of a scan over every README.
-- content='repos' makes it an external-content index: the text stays in repos
-- and this table only holds the index (a query joins back on rowid = repos.id),
-- so nothing is stored twice.

-- +goose Up
CREATE VIRTUAL TABLE repo_search USING fts5(
	full_name,
	description,
	language,
	topics,
	readme,
	content='repos',
	content_rowid='id',
	-- unicode61 splits on punctuation and accents: "e-commerce" matches
	-- "commerce", and "café" matches "cafe".
	tokenize='unicode61 remove_diacritics 2'
);

-- Triggers keep the index in step with repos. FTS5 external-content tables
-- cannot detect writes on their own, and 'delete' is FTS5's command row that
-- removes a document using its old values (an UPDATE is a delete + insert).
-- goose splits on semicolons, so a trigger body (BEGIN ... END with its own
-- semicolons) must be wrapped in StatementBegin/StatementEnd.
-- +goose StatementBegin
CREATE TRIGGER repo_search_after_insert AFTER INSERT ON repos BEGIN
	INSERT INTO repo_search(rowid, full_name, description, language, topics, readme)
	VALUES (new.id, new.full_name, new.description, new.language, new.topics, new.readme);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER repo_search_after_delete AFTER DELETE ON repos BEGIN
	INSERT INTO repo_search(repo_search, rowid, full_name, description, language, topics, readme)
	VALUES ('delete', old.id, old.full_name, old.description, old.language, old.topics, old.readme);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER repo_search_after_update AFTER UPDATE OF full_name, description, language, topics, readme ON repos BEGIN
	INSERT INTO repo_search(repo_search, rowid, full_name, description, language, topics, readme)
	VALUES ('delete', old.id, old.full_name, old.description, old.language, old.topics, old.readme);
	INSERT INTO repo_search(rowid, full_name, description, language, topics, readme)
	VALUES (new.id, new.full_name, new.description, new.language, new.topics, new.readme);
END;
-- +goose StatementEnd

-- Index the repos already stored when this migration runs.
INSERT INTO repo_search(repo_search) VALUES ('rebuild');

-- +goose Down
DROP TRIGGER repo_search_after_update;
DROP TRIGGER repo_search_after_delete;
DROP TRIGGER repo_search_after_insert;
DROP TABLE repo_search;
