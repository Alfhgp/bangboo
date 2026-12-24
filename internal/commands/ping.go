package commands

import (
	"fmt"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/discord/reply"
)

func pingCommand() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "ping",
			Description: "Checa se estou bem.",
		},
		Run: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			return reply.Private(s, i, fmt.Sprintf("Pong! %dms", s.HeartbeatLatency().Milliseconds()))
		},
	}
}
