package general

import (
	"fmt"

	"github.com/alfhgp/bangboo/internal/bangboo"
)

func New() *bangboo.Plugin {
	return &bangboo.Plugin{
		Name:     "general",
		Commands: []*bangboo.Command{pingCommand()},
	}
}

func pingCommand() *bangboo.Command {
	return &bangboo.Command{
		Name:           "ping",
		Description:    "Checa se estou bem.",
		BotPermissions: bangboo.SendMessages,
		Run: func(c *bangboo.Context) error {
			return c.Reply(bangboo.Response{
				Content:   fmt.Sprintf("Pong! %dms", c.Session.HeartbeatLatency().Milliseconds()),
				Ephemeral: true,
			})
		},
	}
}
