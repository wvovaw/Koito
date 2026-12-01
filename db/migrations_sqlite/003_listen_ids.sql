-- +goose Up
--
-- Listens used PRIMARY KEY (track_id, listened_at), which gives an individual
-- scrobble no addressable identity: clients could only identify a listen by
-- guessing the (track_id, listened_at) pair. This migration rebuilds the table
-- with `id INTEGER PRIMARY KEY AUTOINCREMENT` so the API can return an id and
-- delete exactly that listen.
--
-- Why rebuild instead of ALTER TABLE: SQLite cannot add a PRIMARY KEY column to
-- an existing table, so the table is recreated in place. The rebuild runs inside
-- goose's transaction (DDL is transactional in SQLite) and listens is a child
-- table with no foreign keys pointing at it, so the drop/rename is atomic and
-- PRAGMA foreign_keys does not need to be disabled (it would be a no-op inside a
-- transaction anyway).
--
-- Why UNIQUE (track_id, listened_at) is kept: it still prevents duplicate
-- scrobbles, every existing query keeps its guarantees, and it makes the Down
-- migration lossless because no two rows can share a key that would collapse on
-- the way back. Widening the key to (user_id, track_id, listened_at) is a
-- separate change and is deliberately not done here.
--
-- Why AUTOINCREMENT: ids are monotonically increasing and are never reused,
-- even after the newest listen is deleted or after a restart, because SQLite
-- tracks the high-water mark in sqlite_sequence.
--
-- Rows are copied in rowid order so the assigned ids keep the existing insertion
-- order of the old table.
--
-- `id` is a local, per-instance identifier. It is intentionally absent from the
-- Koito export format: importing an export inserts the listens as new rows and
-- lets SQLite assign fresh ids, so ids from another database never leak in.
CREATE TABLE listens_new (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    track_id    INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
    listened_at INTEGER NOT NULL,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    client      TEXT NOT NULL DEFAULT '',
    UNIQUE (track_id, listened_at)
);

INSERT INTO listens_new (track_id, listened_at, user_id, client)
SELECT track_id, listened_at, user_id, client FROM listens ORDER BY rowid;

DROP TABLE listens;

ALTER TABLE listens_new RENAME TO listens;

CREATE INDEX IF NOT EXISTS idx_listens_listened_at            ON listens(listened_at);
CREATE INDEX IF NOT EXISTS idx_listens_track_id               ON listens(track_id);
CREATE INDEX IF NOT EXISTS idx_listens_track_id_listened_at   ON listens(track_id, listened_at);
CREATE INDEX IF NOT EXISTS idx_listens_user_id                ON listens(user_id);

-- +goose Down
--
-- Restoring the old schema is lossless: UNIQUE (track_id, listened_at) is
-- maintained in the rebuilt table above, so the copy back cannot hit a duplicate
-- key. Listen ids are dropped here; they are disposable local row identifiers,
-- and rolling forward again reassigns them in the same insertion order.
CREATE TABLE listens_old (
    track_id    INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
    listened_at INTEGER NOT NULL,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    client      TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (track_id, listened_at)
);

INSERT INTO listens_old (track_id, listened_at, user_id, client)
SELECT track_id, listened_at, user_id, client FROM listens ORDER BY id;

DROP TABLE listens;

ALTER TABLE listens_old RENAME TO listens;

CREATE INDEX IF NOT EXISTS idx_listens_listened_at            ON listens(listened_at);
CREATE INDEX IF NOT EXISTS idx_listens_track_id               ON listens(track_id);
CREATE INDEX IF NOT EXISTS idx_listens_track_id_listened_at   ON listens(track_id, listened_at);
CREATE INDEX IF NOT EXISTS idx_listens_user_id                ON listens(user_id);
