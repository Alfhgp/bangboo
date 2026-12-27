package database

import (
	"context"
	"database/sql"
	"fmt"
)

func createGame(ctx context.Context, tx *sql.Tx, name, channelID, hostID string) (int64, error) {
	var id int64

	err := tx.QueryRowContext(ctx, `
		INSERT INTO games (name, channel_id, host_id) VALUES (?, ?, ?)
		RETURNING id`, name, channelID, hostID).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("create game: %w", err)
	}

	return id, nil
}

func addGamePlayer(ctx context.Context, tx *sql.Tx, gameID int64, memberID string, position int) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO game_players (game_id, member_id, position) VALUES (?, ?, ?)`, gameID, memberID, position)
	if err != nil {
		return fmt.Errorf("add game player: %w", err)
	}

	return nil
}
