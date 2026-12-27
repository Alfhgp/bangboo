package general

import (
	"fmt"

	"github.com/alfhgp/bangboo/internal/bangboo"
	"github.com/bwmarrin/discordgo"
)

var Plugin = &bangboo.Plugin{
	Name:     "general",
	Commands: []*bangboo.Command{pingCommand},
}

var pingCommand = &bangboo.Command{
	Name:           "ping",
	Description:    "Checa se estou bem.",
	BotPermissions: discordgo.PermissionSendMessages,
	Run: func(c *bangboo.Context) error {
		return c.Reply(bangboo.Response{
			Content:   fmt.Sprintf("Pong! %dms", c.Session.HeartbeatLatency().Milliseconds()),
			Ephemeral: true,
		})
	},
}
