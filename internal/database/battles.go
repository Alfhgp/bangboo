package database

import (
	"context"
	"database/sql"
	"fmt"
)

type BattlePlayer struct {
	MemberID string
	Wins     int
	Kills    int
	Deaths   int
}

func SaveBattle(ctx context.Context, db *sql.DB, channelID, hostID string, players []BattlePlayer) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	gameID, err := createGame(ctx, tx, "battleroyale", channelID, hostID)
	if err != nil {
		return err
	}

	for i, player := range players {
		if err := addBattleResult(ctx, tx, player.MemberID, player.Wins, player.Kills, player.Deaths); err != nil {
			return err
		}

		if err := addGamePlayer(ctx, tx, gameID, player.MemberID, i+1); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}
