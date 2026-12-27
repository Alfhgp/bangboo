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

func SaveRace(ctx context.Context, db *sql.DB, channelID, hostID string, runners []RaceRunner) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	gameID, err := createGame(ctx, tx, "race", channelID, hostID)
	if err != nil {
		return err
	}

	for i, runner := range runners {
		if err := addRaceResult(ctx, tx, runner.MemberID, runner.Wins, runner.Podiums); err != nil {
			return err
		}

		if err := addGamePlayer(ctx, tx, gameID, runner.MemberID, i+1); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}
