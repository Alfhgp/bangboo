package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
)

type Stat string

const (
	StatRaceWins   Stat = "race_wins"
	StatBattleWins Stat = "battle_wins"
)

var stats = []Stat{
	StatRaceWins,
	StatBattleWins,
}

var errUnknownStat = errors.New("database: unknown stat")

type RankingEntry struct {
	MemberID string
	Value    int
}

func TopMembers(ctx context.Context, db *sql.DB, stat Stat, limit int) ([]RankingEntry, error) {
	if !slices.Contains(stats, stat) {
		return nil, fmt.Errorf("%w: %q", errUnknownStat, stat)
	}

	query := fmt.Sprintf(`
		SELECT id, %[1]s FROM members
		WHERE %[1]s > 0
		ORDER BY %[1]s DESC, id
		LIMIT ?`, stat)

	rows, err := db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("query top members: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	entries := []RankingEntry{}

	for rows.Next() {
		var entry RankingEntry
		if err := rows.Scan(&entry.MemberID, &entry.Value); err != nil {
			return nil, fmt.Errorf("scan top member: %w", err)
		}

		entries = append(entries, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate top members: %w", err)
	}

	return entries, nil
}
