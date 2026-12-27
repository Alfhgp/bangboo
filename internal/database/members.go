package database

import (
	"context"
	"database/sql"
	"fmt"
)

func addRaceResult(ctx context.Context, tx *sql.Tx, id string, wins, podiums int) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO members (id, race_wins, race_podiums, race_matches) VALUES (?, ?, ?, 1)
		ON CONFLICT (id) DO UPDATE SET
			race_wins = race_wins + excluded.race_wins,
			race_podiums = race_podiums + excluded.race_podiums,
			race_matches = race_matches + 1`, id, wins, podiums)
	if err != nil {
		return fmt.Errorf("add race result: %w", err)
	}

	return nil
}

func addBattleResult(ctx context.Context, tx *sql.Tx, id string, wins, kills, deaths int) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO members (id, battle_wins, battle_kills, battle_deaths, battle_matches) VALUES (?, ?, ?, ?, 1)
		ON CONFLICT (id) DO UPDATE SET
			battle_wins = battle_wins + excluded.battle_wins,
			battle_kills = battle_kills + excluded.battle_kills,
			battle_deaths = battle_deaths + excluded.battle_deaths,
			battle_matches = battle_matches + 1`, id, wins, kills, deaths)
	if err != nil {
		return fmt.Errorf("add battle result: %w", err)
	}

	return nil
}
