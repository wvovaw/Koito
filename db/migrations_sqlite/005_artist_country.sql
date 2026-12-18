-- +goose Up
ALTER TABLE artists ADD COLUMN country TEXT;
ALTER TABLE artists ADD COLUMN country_source TEXT;

-- +goose Down
ALTER TABLE artists DROP COLUMN country_source;
ALTER TABLE artists DROP COLUMN country;
