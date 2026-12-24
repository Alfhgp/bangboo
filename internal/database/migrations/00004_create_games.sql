-- +goose Up
CREATE TABLE games (
    id         INTEGER PRIMARY KEY,
    name       TEXT NOT NULL,
    channel_id TEXT NOT NULL,
    host_id    TEXT NOT NULL,
    played_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE game_players (
    game_id   INTEGER NOT NULL REFERENCES games (id) ON DELETE CASCADE,
    member_id TEXT NOT NULL REFERENCES members (id) ON DELETE CASCADE,
    position  INTEGER NOT NULL,
    PRIMARY KEY (game_id, member_id)
);

CREATE INDEX game_players_member_id_idx ON game_players (member_id);

-- +goose Down
DROP TABLE game_players;
DROP TABLE games;
