-- name: CreateGame :one
INSERT INTO games (name, channel_id, host_id)
VALUES (?, ?, ?)
RETURNING id;

-- name: AddGamePlayer :exec
INSERT INTO game_players (game_id, member_id, position)
VALUES (?, ?, ?);
