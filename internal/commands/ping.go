package commands

import (
	"fmt"

	"github.com/bwmarrin/discordgo"
)

func pingCommand() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "ping",
			Description: "Checa se estou bem.",
		},
		Run: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseChannelMessageWithSource,
				Data: &discordgo.InteractionResponseData{
					Flags:   discordgo.MessageFlagsEphemeral,
					Content: fmt.Sprintf("Pong! %dms", s.HeartbeatLatency().Milliseconds()),
				},
			})
		},
	}
}
