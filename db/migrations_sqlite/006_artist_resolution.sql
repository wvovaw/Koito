-- +goose Up
ALTER TABLE artists ADD COLUMN resolution_status TEXT NOT NULL DEFAULT 'pending'
    CHECK (resolution_status IN ('pending', 'resolved', 'needs_review'));
ALTER TABLE artists ADD COLUMN resolution_reason TEXT
    CHECK (resolution_reason IS NULL OR resolution_reason IN ('not_found', 'ambiguous', 'no_country'));

UPDATE artists
SET country = NULL
WHERE country IS NOT NULL AND TRIM(country) = '';

UPDATE artists
SET resolution_status = 'resolved', resolution_reason = NULL
WHERE country IS NOT NULL AND TRIM(country) <> ''
  AND musicbrainz_id IS NOT NULL AND TRIM(musicbrainz_id) <> '';

UPDATE artists
SET resolution_status = 'pending', resolution_reason = NULL
WHERE country IS NULL OR TRIM(country) = ''
   OR musicbrainz_id IS NULL OR TRIM(musicbrainz_id) = '';

UPDATE artists
SET country_source = NULL
WHERE country IS NULL OR TRIM(country) = '';

CREATE INDEX IF NOT EXISTS idx_artists_resolution_status ON artists(resolution_status);

-- +goose Down
DROP INDEX IF EXISTS idx_artists_resolution_status;
ALTER TABLE artists DROP COLUMN resolution_reason;
ALTER TABLE artists DROP COLUMN resolution_status;
