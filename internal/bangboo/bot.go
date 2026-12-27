package bangboo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/config"
	"github.com/alfhgp/bangboo/internal/discord/emoji"
)

var errCommandRegistered = errors.New("bangboo: command is already registered")

type Bot struct {
	session    *discordgo.Session
	db         *sql.DB
	guildID    string
	logger     *slog.Logger
	commands   map[string]*Command
	defs       []*discordgo.ApplicationCommand
	components *router
}

func New(cfg config.Config, db *sql.DB, logger *slog.Logger) (*Bot, error) {
	session, err := discordgo.New("Bot " + cfg.Token)
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	session.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages

	b := &Bot{
		session:    session,
		db:         db,
		guildID:    cfg.GuildID,
		logger:     logger,
		commands:   make(map[string]*Command),
		components: newRouter(),
	}

	session.AddHandler(b.onReady)
	session.AddHandler(b.onInteraction)

	return b, nil
}

func (b *Bot) Use(plugins ...*Plugin) error {
	for _, p := range plugins {
		if err := b.load(p); err != nil {
			return fmt.Errorf("load plugin %q: %w", p.Name, err)
		}

		b.logger.Info("plugin loaded", "plugin", p.Name)
	}

	return nil
}

func (b *Bot) load(p *Plugin) error {
	for _, c := range p.Commands {
		if _, exists := b.commands[c.Name]; exists {
			return fmt.Errorf("command %q: %w", c.Name, errCommandRegistered)
		}

		b.commands[c.Name] = c
		b.defs = append(b.defs, c.definition())
	}

	for _, c := range p.Components {
		if err := b.components.add(c); err != nil {
			return err
		}
	}

	for _, h := range p.Events {
		b.session.AddHandler(h)
	}

	return nil
}

func (b *Bot) Run(ctx context.Context) error {
	if err := b.session.Open(); err != nil {
		return fmt.Errorf("open session: %w", err)
	}
	defer func() {
		if err := b.session.Close(); err != nil {
			b.logger.Error("close session", "err", err)
		}
	}()

	appID := b.session.State.User.ID
	if _, err := b.session.ApplicationCommandBulkOverwrite(appID, b.guildID, b.defs); err != nil {
		return fmt.Errorf("register commands: %w", err)
	}

	b.logger.Info("commands registered", "count", len(b.defs), "guild", b.guildID)

	<-ctx.Done()
	b.logger.Info("shutting down")

	return nil
}

func (b *Bot) onReady(s *discordgo.Session, r *discordgo.Ready) {
	b.logger.Info("logged in", "user", r.User.String())
}

func (b *Bot) onInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	switch i.Type {
	case discordgo.InteractionApplicationCommand:
		cmd, ok := b.commands[i.ApplicationCommandData().Name]
		if !ok {
			return
		}

		c := &Context{InteractionCreate: i, Session: s, DB: b.db}

		if missing := missingPermissions(i.AppPermissions, cmd.BotPermissions); missing != 0 {
			content := fmt.Sprintf(
				"%s Preciso das permissões de %s aqui para usar este comando.",
				emoji.Perm,
				describePermissions(missing),
			)

			if err := c.Reply(Response{Content: content, Ephemeral: true}); err != nil {
				b.logger.Error("reply missing permissions", "command", cmd.Name, "err", err)
			}

			return
		}

		b.run(c, cmd.Name, cmd.Run)
	case discordgo.InteractionMessageComponent:
		component, params, ok := b.components.find(i.MessageComponentData().CustomID)
		if !ok {
			return
		}

		b.run(&Context{InteractionCreate: i, Session: s, DB: b.db, params: params}, component.ID, component.Run)
	}
}

func (b *Bot) run(c *Context, name string, handler func(c *Context) error) {
	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("panic: %v\n%s", r, debug.Stack())
			}
		}()

		return handler(c)
	}()
	if err == nil {
		return
	}

	b.logger.Error("handler failed", "handler", name, "err", err)

	failure := Response{
		Content:   fmt.Sprintf("%s Ops, algo deu errado do meu lado. Pode tentar de novo daqui a pouco?", emoji.Alert),
		Ephemeral: true,
	}

	if err := c.Reply(failure); err != nil {
		b.logger.Warn("reply handler failure", "handler", name, "err", err)
	}
}
