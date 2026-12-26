package bot

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/command"
	"github.com/alfhgp/bangboo/internal/config"
)

type Bot struct {
	session *discordgo.Session
	guildID string
	router  *command.Router
	logger  *slog.Logger
}

func New(cfg config.Config, db *sql.DB, logger *slog.Logger) (*Bot, error) {
	session, err := discordgo.New("Bot " + cfg.Token)
	if err != nil {
		return nil, fmt.Errorf("bot: create session: %w", err)
	}

	session.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages

	router := command.NewRouter(logger)
	command.Register(router, db)

	b := &Bot{
		session: session,
		guildID: cfg.GuildID,
		router:  router,
		logger:  logger,
	}

	session.AddHandler(b.onReady)
	session.AddHandler(router.HandleInteraction)
	session.AddHandler(router.HandleMessage)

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
	defs := b.router.Definitions()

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
