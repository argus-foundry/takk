package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// Open applies migrations before exposing the database. Immediate transactions
// serialize check-and-write operations across processes as well as goroutines.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDONLY, 0600)
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)&_txlock=immediate"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}
	return db, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > len(migrations) {
		return fmt.Errorf("unsupported schema version %d", version)
	}
	for index, migration := range migrations[version:] {
		if _, err := tx.ExecContext(ctx, migration); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version+index+1)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

var migrations = []string{`
CREATE TABLE principals (
	id TEXT PRIMARY KEY,
	role TEXT NOT NULL,
	project TEXT NOT NULL,
	session TEXT NOT NULL,
	grants INTEGER NOT NULL
);
CREATE TABLE boards (
	id INTEGER PRIMARY KEY,
	namespace TEXT NOT NULL,
	mode TEXT NOT NULL,
	ownership_key TEXT NOT NULL,
	name TEXT NOT NULL,
	owner TEXT NOT NULL REFERENCES principals(id),
	kinds TEXT,
	event_head INTEGER NOT NULL DEFAULT 0,
	event_floor INTEGER NOT NULL DEFAULT 0,
	UNIQUE(namespace, mode, ownership_key)
);
CREATE TABLE tokens (
	id TEXT PRIMARY KEY,
	principal_id TEXT NOT NULL REFERENCES principals(id),
	digest BLOB NOT NULL UNIQUE,
	board_id INTEGER REFERENCES boards(id),
	expires_at INTEGER NOT NULL,
	revoked INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE members (
	board_id INTEGER NOT NULL REFERENCES boards(id),
	principal_id TEXT NOT NULL REFERENCES principals(id),
	allowed INTEGER NOT NULL,
	PRIMARY KEY(board_id, principal_id)
);
CREATE INDEX members_by_principal ON members(principal_id, board_id);
CREATE TABLE selections (
	namespace TEXT NOT NULL,
	principal_id TEXT NOT NULL REFERENCES principals(id),
	session TEXT NOT NULL,
	board_id INTEGER NOT NULL REFERENCES boards(id),
	PRIMARY KEY(namespace, principal_id, session)
);
CREATE TABLE kinds (
	namespace TEXT NOT NULL,
	key TEXT NOT NULL,
	version INTEGER NOT NULL,
	definition TEXT NOT NULL,
	PRIMARY KEY(namespace, key, version)
);
CREATE TABLE items (
	id INTEGER PRIMARY KEY,
	board_id INTEGER NOT NULL REFERENCES boards(id),
	kind TEXT NOT NULL,
	kind_version INTEGER NOT NULL,
	revision INTEGER NOT NULL,
	payload TEXT NOT NULL,
	state TEXT GENERATED ALWAYS AS (json_extract(payload, '$.state')) VIRTUAL,
	terminal INTEGER GENERATED ALWAYS AS (json_extract(payload, '$.terminal')) VIRTUAL,
	deferred INTEGER GENERATED ALWAYS AS (json_type(payload, '$.deferred_at') IS NOT NULL) VIRTUAL,
	unread INTEGER GENERATED ALWAYS AS (json_extract(payload, '$.attention_unread')) VIRTUAL
);
CREATE INDEX items_by_board ON items(board_id, id);
CREATE TABLE receipts (
	board_id INTEGER NOT NULL REFERENCES boards(id),
	actor_id TEXT NOT NULL REFERENCES principals(id),
	action_id TEXT NOT NULL,
	recipient TEXT NOT NULL REFERENCES principals(id),
	fingerprint BLOB NOT NULL,
	payload TEXT NOT NULL,
	PRIMARY KEY(board_id, actor_id, action_id)
);
CREATE TABLE events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	board_id INTEGER NOT NULL REFERENCES boards(id),
	item_id INTEGER NOT NULL REFERENCES items(id),
	revision INTEGER NOT NULL,
	operation TEXT NOT NULL,
	at TEXT NOT NULL
);
CREATE INDEX events_by_board ON events(board_id, id);
CREATE TABLE notices (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	board_id INTEGER NOT NULL REFERENCES boards(id)
);
CREATE TABLE notice_recipients (
	notice_id INTEGER NOT NULL REFERENCES notices(id),
	recipient TEXT NOT NULL REFERENCES principals(id),
	payload TEXT NOT NULL,
	acked INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY(notice_id, recipient)
);
CREATE INDEX notices_by_board ON notices(board_id, id);
CREATE INDEX notices_by_recipient ON notice_recipients(recipient, notice_id) WHERE acked = 0;
`, `
CREATE TABLE human_sessions (
	ticket_digest BLOB PRIMARY KEY,
	ticket_expires INTEGER NOT NULL,
	session_digest BLOB UNIQUE,
	session_expires INTEGER NOT NULL DEFAULT 0,
	issuer_token TEXT NOT NULL REFERENCES tokens(id),
	principal_id TEXT NOT NULL REFERENCES principals(id),
	board_ids TEXT NOT NULL,
	csrf TEXT
);
`, `
ALTER TABLE notice_recipients ADD COLUMN wake_claim TEXT;
`, `
CREATE TABLE onboarding (
    board_id INTEGER PRIMARY KEY REFERENCES boards(id),
    step TEXT NOT NULL,
    item_id INTEGER NOT NULL REFERENCES items(id),
    domain_item_id INTEGER REFERENCES items(id)
);
`, `
-- Add GrantCreateBoard (32) to the original default CLI agent grants (143).
UPDATE principals SET grants = grants | 32
WHERE role='agent' AND grants=143 AND (id=('agent-' || project) OR id GLOB 'session-agent-*');
`, `
ALTER TABLE onboarding ADD COLUMN domain_todos TEXT;
UPDATE boards SET kinds='["decision","action","fyi","todo"]' WHERE mode='onboarding';
`, `
ALTER TABLE human_sessions ADD COLUMN ticket_origin TEXT;
`, `
ALTER TABLE principals ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE boards ADD COLUMN external_key TEXT;
ALTER TABLE boards ADD COLUMN parent_board_id INTEGER REFERENCES boards(id);
ALTER TABLE boards ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0;
ALTER TABLE boards ADD COLUMN title TEXT;
ALTER TABLE boards ADD COLUMN hidden INTEGER NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX boards_external_key ON boards(namespace,external_key) WHERE external_key IS NOT NULL;
ALTER TABLE items ADD COLUMN import_fingerprint BLOB;
ALTER TABLE human_sessions ADD COLUMN return_link TEXT;
ALTER TABLE human_sessions ADD COLUMN session_origin TEXT;
CREATE TABLE imported_receipts (
	board_id INTEGER NOT NULL REFERENCES boards(id),
	actor_id TEXT NOT NULL,
	action_id TEXT NOT NULL,
	recipient TEXT NOT NULL REFERENCES principals(id),
	fingerprint BLOB,
	payload TEXT NOT NULL,
	PRIMARY KEY(board_id,actor_id,action_id)
);
`, `
ALTER TABLE boards ADD COLUMN event_prune_version INTEGER NOT NULL DEFAULT 0;
CREATE TABLE board_sequences (
	name TEXT PRIMARY KEY,
	value INTEGER NOT NULL
);
INSERT INTO board_sequences(name,value) SELECT 'item',COALESCE(MAX(id),0) FROM items;
INSERT INTO board_sequences(name,value) VALUES('event_prune',0);
CREATE TABLE retired_item_ids (id INTEGER PRIMARY KEY);
CREATE TRIGGER items_record_allocated_id AFTER INSERT ON items BEGIN
	UPDATE board_sequences SET value=MAX(value,NEW.id) WHERE name='item';
END;
CREATE TRIGGER items_record_retired_id AFTER DELETE ON items BEGIN
	INSERT INTO retired_item_ids(id) VALUES(OLD.id);
END;
`, `
ALTER TABLE events ADD COLUMN principal_id TEXT NOT NULL DEFAULT '';
ALTER TABLE events ADD COLUMN relayed_by TEXT NOT NULL DEFAULT '';
`, `
-- Terminal transitions set updated_at. Separate seconds and nanoseconds to
-- preserve the precision of RFC3339Nano values, including imported offsets.
ALTER TABLE items ADD COLUMN item_updated_at TEXT
	GENERATED ALWAYS AS (json_extract(payload, '$.updated_at')) VIRTUAL;
ALTER TABLE items ADD COLUMN terminal_second INTEGER GENERATED ALWAYS AS (
	unixepoch(substr(item_updated_at, 1, 19)) +
	(CASE substr(item_updated_at, -6, 1) WHEN '+' THEN -1 WHEN '-' THEN 1 ELSE 0 END) *
	(CAST(substr(item_updated_at, -5, 2) AS INTEGER) * 3600 +
	 CAST(substr(item_updated_at, -2, 2) AS INTEGER) * 60)
) VIRTUAL;
ALTER TABLE items ADD COLUMN terminal_nanosecond INTEGER GENERATED ALWAYS AS (
	CASE WHEN substr(item_updated_at, 20, 1) = '.' THEN
		CAST(substr(substr(item_updated_at, 21, length(item_updated_at) - 20 -
			CASE WHEN substr(item_updated_at, -1) = 'Z' THEN 1 ELSE 6 END
		) || '000000000', 1, 9) AS INTEGER)
	ELSE 0 END
) VIRTUAL;
-- Offset seconds to cover the full RFC3339 year range with unsigned decimal.
-- Including the ID in the fixed-width key lets SQLite seek through ties.
ALTER TABLE items ADD COLUMN terminal_key TEXT GENERATED ALWAYS AS (
	printf('%012d%09d%019d', terminal_second + 70000000000, terminal_nanosecond, id)
) VIRTUAL;
CREATE INDEX items_recent_terminal
	ON items(board_id, terminal_key DESC) WHERE terminal=1;
CREATE INDEX items_recent_terminal_by_kind
	ON items(board_id, kind, terminal_key DESC) WHERE terminal=1;
`, `
-- The installation kind catalog. Built-ins need no row. Custom kinds the
-- setup path created from the kinds setting carry its fixed purpose.
CREATE TABLE kind_settings (
	namespace TEXT NOT NULL,
	key TEXT NOT NULL,
	origin TEXT NOT NULL CHECK(origin IN ('builtin','settings','host')),
	disabled INTEGER NOT NULL DEFAULT 0,
	deleted INTEGER NOT NULL DEFAULT 0,
	guidance TEXT,
	-- A Settings kind with auto_default=1 is always in the default list. Kinds
	-- the setup path created are in it only while the kinds setting names them.
	auto_default INTEGER NOT NULL DEFAULT 1,
	PRIMARY KEY(namespace, key)
);
INSERT INTO kind_settings(namespace, key, origin, auto_default)
SELECT k.namespace, k.key,
	CASE WHEN json_extract(k.definition, '$.purpose') = 'Share a project update for this custom category.' THEN 'settings' ELSE 'host' END,
	CASE WHEN json_extract(k.definition, '$.purpose') = 'Share a project update for this custom category.' THEN 0 ELSE 1 END
FROM kinds k
WHERE k.version = (SELECT MAX(version) FROM kinds latest WHERE latest.namespace = k.namespace AND latest.key = k.key)
ORDER BY k.namespace, k.key;
`, `
-- Archived boards leave Decide's rail; every access path still works.
ALTER TABLE boards ADD COLUMN archived_at TEXT;
-- Board lifecycle changes. Item events need an item, so boards get their own log.
CREATE TABLE board_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	board_id INTEGER NOT NULL REFERENCES boards(id),
	operation TEXT NOT NULL CHECK(operation IN ('archived','unarchived')),
	at TEXT NOT NULL,
	principal_id TEXT NOT NULL,
	reason TEXT NOT NULL
);
CREATE INDEX board_events_by_board ON board_events(board_id, id);
`, `
-- The theme the human had when the try-a-theme card appeared; a different saved theme closes it.
ALTER TABLE onboarding ADD COLUMN theme_baseline TEXT;
`, `
CREATE TABLE reply_attachments (
	board_id INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
	item_id INTEGER NOT NULL REFERENCES items(id) ON DELETE CASCADE,
	principal_id TEXT NOT NULL REFERENCES principals(id),
	id TEXT NOT NULL,
	revision INTEGER NOT NULL,
	session_digest BLOB,
	expires_at INTEGER NOT NULL,
	action_id TEXT,
	position INTEGER,
	media_type TEXT NOT NULL,
	data BLOB NOT NULL,
	PRIMARY KEY(board_id, principal_id, id),
	FOREIGN KEY(board_id, principal_id, action_id)
		REFERENCES receipts(board_id, actor_id, action_id) ON DELETE CASCADE
);
CREATE INDEX reply_attachments_receipt ON reply_attachments(board_id, principal_id, action_id, position);
CREATE INDEX reply_attachments_item ON reply_attachments(board_id, item_id, revision);
CREATE INDEX reply_attachments_expiry ON reply_attachments(expires_at) WHERE action_id IS NULL;
`, `
ALTER TABLE reply_attachments ADD COLUMN agent_media_type TEXT;
ALTER TABLE reply_attachments ADD COLUMN agent_data BLOB;
`, `
-- Action version 2 only adds to version 1, so open actions move to it and can
-- be sent back. Revision, content and read state are unchanged.
UPDATE items SET kind_version=2, payload=json_set(payload,'$.kind_version',2)
WHERE kind='action' AND kind_version=1 AND terminal=0;
`, `
-- Todo version 4 adds send back to todos not yet started, so those move to it.
-- Started and closed todos keep their version; nothing else changes.
UPDATE items SET kind_version=4, payload=json_set(payload,'$.kind_version',4)
WHERE kind='todo' AND kind_version<4 AND state='open';
`}
