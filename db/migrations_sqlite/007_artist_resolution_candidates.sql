-- +goose Up
ALTER TABLE artists ADD COLUMN resolution_candidates_fetched_at INTEGER;

CREATE TABLE artist_resolution_candidates (
    artist_id      INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
    position       INTEGER NOT NULL,
    mbid           TEXT NOT NULL,
    name           TEXT NOT NULL,
    disambiguation TEXT,
    country        TEXT,
    area           TEXT,
    type           TEXT,
    gender         TEXT,
    begin_date     TEXT,
    end_date       TEXT,
    ended          INTEGER NOT NULL DEFAULT 0,
    score          INTEGER NOT NULL DEFAULT 0,
    aliases_json   TEXT NOT NULL DEFAULT '[]',
    fetched_at     INTEGER NOT NULL,
    PRIMARY KEY (artist_id, mbid)
);

CREATE INDEX IF NOT EXISTS idx_artist_resolution_candidates_artist_position
    ON artist_resolution_candidates(artist_id, position);

-- +goose Down
DROP INDEX IF EXISTS idx_artist_resolution_candidates_artist_position;
DROP TABLE IF EXISTS artist_resolution_candidates;
ALTER TABLE artists DROP COLUMN resolution_candidates_fetched_at;
