-- +goose Up
-- Persistent redirects for incoming scrobbles. A redirect is matched by the
-- normalized source artist/title/album before normal catalog association, so
-- future scrobbles of a merged or misnamed track land on the chosen target
-- track without recreating the old catalog entries.
CREATE TABLE track_redirects (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    source_artist  TEXT NOT NULL DEFAULT '',
    source_title   TEXT NOT NULL,
    source_album   TEXT NOT NULL DEFAULT '',
    display_artist TEXT NOT NULL DEFAULT '',
    display_title  TEXT NOT NULL,
    display_album  TEXT NOT NULL DEFAULT '',
    target_track_id INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
    origin         TEXT NOT NULL DEFAULT 'manual',
    enabled        INTEGER NOT NULL DEFAULT 1,
    created_at     INTEGER NOT NULL,
    UNIQUE (source_artist, source_title, source_album)
);

CREATE INDEX idx_track_redirects_lookup
    ON track_redirects(source_title, source_artist, source_album);
CREATE INDEX idx_track_redirects_target
    ON track_redirects(target_track_id);

-- +goose Down
DROP TABLE track_redirects;
