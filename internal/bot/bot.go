package bot

import (
	"context"
	"fmt"
	"log/slog"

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

	session.Identify.Intents = discordgo.IntentsGuilds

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

func (b *Bot) onInteractionCreate(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}

	name := i.ApplicationCommandData().Name

	cmd, ok := b.commands[name]
	if !ok {
		b.logger.Warn("unknown command", "name", name)
		return
	}

	if err := cmd.Run(s, i); err != nil {
		b.logger.Error("command failed", "name", name, "err", err)
	}
}
