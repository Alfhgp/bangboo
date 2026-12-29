package bangboo

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/discord"
)

type Response struct {
	Content    string
	Embeds     []*discordgo.MessageEmbed
	Components []discordgo.MessageComponent
	Files      []*discordgo.File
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

	live         *liveRegistry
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

func (c *Context) OriginID() string {
	origin := c.origin()
	if origin == nil {
		return ""
	}

	return origin.ID
}

func (c *Context) OriginUserID() string {
	origin := c.origin()
	if origin == nil || origin.User == nil {
		return ""
	}

	return origin.User.ID
}

func (c *Context) origin() *discordgo.MessageInteractionMetadata {
	if c.Message == nil {
		return nil
	}

	return c.Message.InteractionMetadata
}

func (c *Context) Guild() (*discordgo.Guild, error) {
	if guild, err := c.Session.State.Guild(c.GuildID); err == nil {
		return guild, nil
	}

	guild, err := c.Session.Guild(c.GuildID, discordgo.WithContext(c.Ctx))
	if err != nil {
		return nil, fmt.Errorf("fetch guild: %w", err)
	}

	return guild, nil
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
			Files:      r.Files,
			Flags:      r.flags(),
		})

		return err
	}

	return c.respond(discordgo.InteractionResponseChannelMessageWithSource, &discordgo.InteractionResponseData{
		Content:    r.Content,
		Embeds:     r.Embeds,
		Components: r.Components,
		Files:      r.Files,
		Flags:      r.flags(),
	})
}

func (c *Context) Update(r Response) error {
	return c.respond(discordgo.InteractionResponseUpdateMessage, &discordgo.InteractionResponseData{
		Content:    r.Content,
		Embeds:     r.Embeds,
		Components: r.Components,
		Files:      r.Files,
	})
}

func (c *Context) Ack() error {
	return c.respond(discordgo.InteractionResponseDeferredMessageUpdate, nil)
}

func (c *Context) Defer() error {
	return c.respond(discordgo.InteractionResponseDeferredChannelMessageWithSource, nil)
}

func (c *Context) Edit(r Response) error {
	attachments := make([]*discordgo.MessageAttachment, 0, len(r.Files))
	for i, file := range r.Files {
		attachments = append(attachments, &discordgo.MessageAttachment{ID: strconv.Itoa(i), Filename: file.Name})
	}

	_, err := c.Session.InteractionResponseEdit(c.Interaction, &discordgo.WebhookEdit{
		Content:     &r.Content,
		Embeds:      &r.Embeds,
		Components:  &r.Components,
		Files:       r.Files,
		Attachments: &attachments,
	})

	return err
}

func (c *Context) Delete() error {
	err := c.Session.InteractionResponseDelete(c.Interaction)
	if discord.IsUnknownMessage(err) {
		return nil
	}

	return err
}

func (c *Context) Send(r Response) (*discordgo.Message, error) {
	return c.Session.ChannelMessageSendComplex(c.ChannelID, &discordgo.MessageSend{
		Content:    r.Content,
		Embeds:     r.Embeds,
		Components: r.Components,
		Files:      r.Files,
	})
}

func (c *Context) EditMessage(messageID string, r Response) error {
	embeds := r.Embeds
	if embeds == nil {
		embeds = []*discordgo.MessageEmbed{}
	}

	components := r.Components
	if components == nil {
		components = []discordgo.MessageComponent{}
	}

	_, err := c.Session.ChannelMessageEditComplex(&discordgo.MessageEdit{
		ID:         messageID,
		Channel:    c.ChannelID,
		Content:    &r.Content,
		Embeds:     &embeds,
		Components: &components,
	})

	return err
}

func (c *Context) DeleteMessage(messageID string) error {
	err := c.Session.ChannelMessageDelete(c.ChannelID, messageID)
	if discord.IsUnknownMessage(err) {
		return nil
	}

	return err
}

func (c *Context) respond(kind discordgo.InteractionResponseType, data *discordgo.InteractionResponseData) error {
	err := c.Session.InteractionRespond(c.Interaction, &discordgo.InteractionResponse{Type: kind, Data: data})
	if err == nil {
		c.hasResponded = true
	}

	return err
}
