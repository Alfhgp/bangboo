package bot

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/commands"
	"github.com/alfhgp/bangboo/internal/config"
	"github.com/alfhgp/bangboo/internal/database"
)

type Bot struct {
	session  *discordgo.Session
	guildID  string
	commands map[string]commands.Command
	logger   *slog.Logger
}

func New(cfg config.Config, queries *database.Queries, logger *slog.Logger) (*Bot, error) {
	session, err := discordgo.New("Bot " + cfg.Token)
	if err != nil {
		return nil, fmt.Errorf("bot: create session: %w", err)
	}

	session.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages

	b := &Bot{
		session:  session,
		guildID:  cfg.GuildID,
		commands: make(map[string]commands.Command),
		logger:   logger,
	}

	for _, cmd := range commands.All(queries) {
		b.commands[cmd.Definition.Name] = cmd
	}

	session.AddHandler(b.onReady)
	session.AddHandler(b.onInteractionCreate)
	session.AddHandler(b.onMessageCreate)

	return b, nil
}

func (b *Bot) Run(ctx context.Context) error {
	if err := b.session.Open(); err != nil {
		return fmt.Errorf("bot: open session: %w", err)
	}
	defer func() {
		if err := b.session.Close(); err != nil {
			b.logger.Error("close session", "err", err)
		}
	}()

	if err := b.registerCommands(); err != nil {
		return err
	}

	b.logger.Info("bot is running, press CTRL-C to exit")
	<-ctx.Done()
	b.logger.Info("shutting down")

	return nil
}

func (b *Bot) registerCommands() error {
	defs := make([]*discordgo.ApplicationCommand, 0, len(b.commands))
	for _, cmd := range b.commands {
		defs = append(defs, cmd.Definition)
	}

	appID := b.session.State.User.ID
	if _, err := b.session.ApplicationCommandBulkOverwrite(appID, b.guildID, defs); err != nil {
		return fmt.Errorf("bot: register commands: %w", err)
	}

	b.logger.Info("commands registered", "count", len(defs), "guild", b.guildID)

	return nil
}

func (b *Bot) onReady(s *discordgo.Session, r *discordgo.Ready) {
	b.logger.Info("logged in", "user", r.User.String())
}

func (b *Bot) onMessageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	for _, cmd := range b.commands {
		if cmd.Message != nil {
			cmd.Message(s, m)
		}
	}
}

func (b *Bot) onInteractionCreate(s *discordgo.Session, i *discordgo.InteractionCreate) {
	var name string

	switch i.Type {
	case discordgo.InteractionApplicationCommand:
		name = i.ApplicationCommandData().Name
	case discordgo.InteractionMessageComponent:
		name, _, _ = strings.Cut(i.MessageComponentData().CustomID, ":")
	default:
		return
	}

	cmd, ok := b.commands[name]
	if !ok {
		b.logger.Warn("unknown command", "name", name)
		return
	}

	run := cmd.Run
	if i.Type == discordgo.InteractionMessageComponent {
		run = cmd.Component
	}

	if run == nil {
		b.logger.Warn("command has no component handler", "name", name)
		return
	}

	if err := run(s, i); err != nil {
		b.logger.Error("command failed", "name", name, "err", err)
	}
}
