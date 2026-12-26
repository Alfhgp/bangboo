-- name: GetMember :one
SELECT * FROM members
WHERE id = ?;

-- name: DeleteMember :exec
DELETE FROM members
WHERE id = ?;

-- name: RecordRaceResult :exec
INSERT INTO members (id, race_wins, race_podiums, race_matches)
VALUES (sqlc.arg(id), sqlc.arg(wins), sqlc.arg(podiums), 1)
ON CONFLICT (id) DO UPDATE SET
    race_wins = race_wins + excluded.race_wins,
    race_podiums = race_podiums + excluded.race_podiums,
    race_matches = race_matches + 1;

-- name: RecordBattleResult :exec
INSERT INTO members (id, battle_wins, battle_kills, battle_deaths, battle_matches)
VALUES (sqlc.arg(id), sqlc.arg(wins), sqlc.arg(kills), sqlc.arg(deaths), 1)
ON CONFLICT (id) DO UPDATE SET
    battle_wins = battle_wins + excluded.battle_wins,
    battle_kills = battle_kills + excluded.battle_kills,
    battle_deaths = battle_deaths + excluded.battle_deaths,
    battle_matches = battle_matches + 1;
