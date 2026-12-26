package command

import (
	"fmt"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/discord/reply"
)

func registerPing(router *Router) {
	router.AddCommand(Command{
		Name:        "ping",
		Description: "Checa se estou bem.",
		Run: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			return reply.Private(s, i, fmt.Sprintf("Pong! %dms", s.HeartbeatLatency().Milliseconds()))
		},
	})
}
