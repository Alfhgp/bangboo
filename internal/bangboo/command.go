package bangboo

import (
	"time"

	"github.com/bwmarrin/discordgo"
)

type Command struct {
	Name           string
	Description    string
	Options        []*discordgo.ApplicationCommandOption
	BotPermissions int64
	Cooldown       time.Duration
	Run            func(c *Context) error
}

func (c *Command) definition() *discordgo.ApplicationCommand {
	return &discordgo.ApplicationCommand{
		Name:        c.Name,
		Description: c.Description,
		Options:     c.Options,
		Contexts:    &[]discordgo.InteractionContextType{discordgo.InteractionContextGuild},
	}
}
