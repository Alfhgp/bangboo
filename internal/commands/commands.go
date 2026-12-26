package commands

import (
	"database/sql"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/games"
	"github.com/alfhgp/bangboo/internal/games/battle"
	"github.com/alfhgp/bangboo/internal/games/race"
)

type Run func(s *discordgo.Session, i *discordgo.InteractionCreate) error

type Command struct {
	Definition *discordgo.ApplicationCommand
	Run        Run
	Component  Run
	Message    func(s *discordgo.Session, m *discordgo.MessageCreate)
}

func All(db *sql.DB) []Command {
	return []Command{
		pingCommand(),
		raceCommand(games.NewTracker[*race.Race](), db),
		battleRoyaleCommand(games.NewTracker[*battle.Battle](), db),
	}
}
