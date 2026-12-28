package bangboo

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/bwmarrin/discordgo"
)

type Response struct {
	Content    string
	Embeds     []*discordgo.MessageEmbed
	Components []discordgo.MessageComponent
	Ephemeral  bool
}

func (r Response) flags() discordgo.MessageFlags {
	if r.Ephemeral {
		return discordgo.MessageFlagsEphemeral
	}

	return 0
}

type Context struct {
	*discordgo.InteractionCreate
	Session *discordgo.Session
	DB      *sql.DB
	Ctx     context.Context
	Logger  *slog.Logger

	params       map[string]string
	hasResponded bool
}

func (c *Context) Param(name string) string {
	return c.params[name]
}

func (c *Context) Values() []string {
	return c.MessageComponentData().Values
}

func (c *Context) UserID() string {
	return c.Member.User.ID
}

func (c *Context) option(name string) *discordgo.ApplicationCommandInteractionDataOption {
	for _, opt := range c.ApplicationCommandData().Options {
		if opt.Name == name {
			return opt
		}
	}

	return nil
}

func (c *Context) Int(name string, fallback int) int {
	opt := c.option(name)
	if opt == nil {
		return fallback
	}

	return int(opt.IntValue())
}

func (c *Context) String(name, fallback string) string {
	opt := c.option(name)
	if opt == nil {
		return fallback
	}

	return opt.StringValue()
}

func (c *Context) Reply(r Response) error {
	if c.hasResponded {
		_, err := c.Session.FollowupMessageCreate(c.Interaction, true, &discordgo.WebhookParams{
			Content:    r.Content,
			Embeds:     r.Embeds,
			Components: r.Components,
			Flags:      r.flags(),
		})
		return err
	}

	return c.respond(discordgo.InteractionResponseChannelMessageWithSource, &discordgo.InteractionResponseData{
		Content:    r.Content,
		Embeds:     r.Embeds,
		Components: r.Components,
		Flags:      r.flags(),
	})
}

func (c *Context) Update(r Response) error {
	return c.respond(discordgo.InteractionResponseUpdateMessage, &discordgo.InteractionResponseData{
		Content:    r.Content,
		Embeds:     r.Embeds,
		Components: r.Components,
	})
}

func (c *Context) Ack() error {
	return c.respond(discordgo.InteractionResponseDeferredMessageUpdate, nil)
}

func (c *Context) Edit(r Response) error {
	_, err := c.Session.InteractionResponseEdit(c.Interaction, &discordgo.WebhookEdit{
		Content:    &r.Content,
		Embeds:     &r.Embeds,
		Components: &r.Components,
	})
	return err
}

func (c *Context) Delete() error {
	return c.Session.InteractionResponseDelete(c.Interaction)
}

func (c *Context) respond(kind discordgo.InteractionResponseType, data *discordgo.InteractionResponseData) error {
	err := c.Session.InteractionRespond(c.Interaction, &discordgo.InteractionResponse{Type: kind, Data: data})
	if err == nil {
		c.hasResponded = true
	}

	return err
}
