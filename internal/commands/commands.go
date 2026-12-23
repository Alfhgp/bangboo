package commands

import (
	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/database"
)

type Run func(s *discordgo.Session, i *discordgo.InteractionCreate) error

type Command struct {
	Definition *discordgo.ApplicationCommand
	Run        Run
}

func All(queries *database.Queries) []Command {
	return []Command{
		ping(),
		raceCommand(),
	}
}
