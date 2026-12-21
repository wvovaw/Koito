-- +goose Up
-- SQLite cannot add a UNIQUE constraint to an existing column without
-- rebuilding the table. Rebuilding the parent tables while foreign keys are
-- enabled cascades deletes into their children (artist_tracks, listens, ...),
-- so enforce the same uniqueness with unique indexes instead. NULL values stay
-- distinct in SQLite unique indexes, matching the original UNIQUE semantics.
CREATE UNIQUE INDEX IF NOT EXISTS idx_artists_musicbrainz_id
    ON artists(musicbrainz_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_releases_musicbrainz_id
    ON releases(musicbrainz_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_tracks_musicbrainz_id
    ON tracks(musicbrainz_id);
