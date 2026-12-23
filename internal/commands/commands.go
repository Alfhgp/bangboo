package commands

import "github.com/bwmarrin/discordgo"

type Run func(s *discordgo.Session, i *discordgo.InteractionCreate) error

type Command struct {
	Definition *discordgo.ApplicationCommand
	Run        Run
}

func All() []Command {
	return []Command{
		ping(),
	}
}
