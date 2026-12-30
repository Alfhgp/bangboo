package database

import (
	"context"
	"database/sql"
	"fmt"
)

type RaceRunner struct {
	MemberID string
	Wins     int
	Podiums  int
}

type BattlePlayer struct {
	MemberID string
	Wins     int
	Kills    int
	Deaths   int
}

func SaveRace(ctx context.Context, db *sql.DB, runners []RaceRunner) error {
	return inTx(ctx, db, func(tx *sql.Tx) error {
		for _, runner := range runners {
			if err := ensureMember(ctx, tx, runner.MemberID); err != nil {
				return err
			}

			_, err := tx.ExecContext(ctx, `
				UPDATE members SET
					race_matches = race_matches + 1,
					race_wins = race_wins + ?,
					race_podiums = race_podiums + ?
				WHERE id = ?`,
				runner.Wins,
				runner.Podiums,
				runner.MemberID,
			)
			if err != nil {
				return fmt.Errorf("update race stats: %w", err)
			}
		}

		return nil
	})
}

func SaveBattle(ctx context.Context, db *sql.DB, players []BattlePlayer) error {
	return inTx(ctx, db, func(tx *sql.Tx) error {
		for _, player := range players {
			if err := ensureMember(ctx, tx, player.MemberID); err != nil {
				return err
			}

			_, err := tx.ExecContext(ctx, `
				UPDATE members SET
					battle_matches = battle_matches + 1,
					battle_wins = battle_wins + ?,
					battle_kills = battle_kills + ?,
					battle_deaths = battle_deaths + ?
				WHERE id = ?`,
				player.Wins,
				player.Kills,
				player.Deaths,
				player.MemberID,
			)
			if err != nil {
				return fmt.Errorf("update battle stats: %w", err)
			}
		}

		return nil
	})
}

func ensureMember(ctx context.Context, tx *sql.Tx, id string) error {
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO members (id) VALUES (?)`, id); err != nil {
		return fmt.Errorf("ensure member: %w", err)
	}

	return nil
}
