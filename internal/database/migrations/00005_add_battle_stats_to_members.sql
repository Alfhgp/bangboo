-- +goose Up
ALTER TABLE members ADD COLUMN battle_wins INTEGER NOT NULL DEFAULT 0;
ALTER TABLE members ADD COLUMN battle_kills INTEGER NOT NULL DEFAULT 0;
ALTER TABLE members ADD COLUMN battle_deaths INTEGER NOT NULL DEFAULT 0;
ALTER TABLE members ADD COLUMN battle_matches INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE members DROP COLUMN battle_matches;
ALTER TABLE members DROP COLUMN battle_deaths;
ALTER TABLE members DROP COLUMN battle_kills;
ALTER TABLE members DROP COLUMN battle_wins;
