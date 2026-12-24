package commands

import (
	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/database"
	"github.com/alfhgp/bangboo/internal/games/race"
)

type Run func(s *discordgo.Session, i *discordgo.InteractionCreate) error

type Command struct {
	Definition *discordgo.ApplicationCommand
	Run        Run
	Component  Run
	Message    func(s *discordgo.Session, m *discordgo.MessageCreate)
}

func All(queries *database.Queries) []Command {
	return []Command{
		pingCommand(),
		raceCommand(race.NewTracker()),
	}
}
