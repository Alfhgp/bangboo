package database

import (
	"context"
	"database/sql"
)

type BattlePlayer struct {
	MemberID string
	Wins     int
	Kills    int
	Deaths   int
}

func SaveBattle(ctx context.Context, db *sql.DB, channelID, hostID string, players []BattlePlayer) error {
	return inTx(ctx, db, func(tx *sql.Tx) error {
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

		return nil
	})
}
