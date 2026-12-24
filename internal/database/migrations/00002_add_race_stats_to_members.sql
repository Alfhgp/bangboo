-- +goose Up
ALTER TABLE members ADD COLUMN race_wins INTEGER NOT NULL DEFAULT 0;
ALTER TABLE members ADD COLUMN race_podiums INTEGER NOT NULL DEFAULT 0;
ALTER TABLE members ADD COLUMN race_matches INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE members DROP COLUMN race_matches;
ALTER TABLE members DROP COLUMN race_podiums;
ALTER TABLE members DROP COLUMN race_wins;
