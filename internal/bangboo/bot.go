package bangboo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/config"
	"github.com/alfhgp/bangboo/internal/discord/emoji"
)

const shutdownTimeout = 20 * time.Second

var errCommandRegistered = errors.New("bangboo: command is already registered")

type Bot struct {
	session    *discordgo.Session
	db         *sql.DB
	guildID    string
	logger     *slog.Logger
	commands   map[string]*Command
	defs       []*discordgo.ApplicationCommand
	components *router
	cooldowns  *cooldowns

	mu       sync.Mutex
	ctx      context.Context
	isClosed bool
	handlers sync.WaitGroup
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
		cooldowns:  newCooldowns(),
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
	b.mu.Lock()
	b.ctx = ctx
	b.mu.Unlock()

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

	b.drain()

	return nil
}

func (b *Bot) drain() {
	b.mu.Lock()
	b.isClosed = true
	b.mu.Unlock()

	done := make(chan struct{})
	go func() {
		b.handlers.Wait()
		close(done)
	}()

	timer := time.NewTimer(shutdownTimeout)
	defer timer.Stop()

	select {
	case <-done:
	case <-timer.C:
		b.logger.Warn("handlers still running after shutdown timeout")
	}
}

func (b *Bot) begin() (context.Context, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.ctx == nil || b.isClosed {
		return nil, false
	}

	b.handlers.Add(1)

	return b.ctx, true
}

func (b *Bot) onReady(_ *discordgo.Session, r *discordgo.Ready) {
	b.logger.Info("logged in", "user", r.User.String())
}

func (b *Bot) onInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	isGuildMember := i.GuildID != "" && i.Member != nil && i.Member.User != nil
	if !isGuildMember {
		return
	}

	ctx, ok := b.begin()
	if !ok {
		reply(&Context{InteractionCreate: i, Session: s, Logger: b.logger}, shuttingDownResponse())
		return
	}
	defer b.handlers.Done()

	c := &Context{
		InteractionCreate: i,
		Session:           s,
		DB:                b.db,
		Ctx:               ctx,
		Logger: b.logger.With(
			"guild", i.GuildID,
			"channel", i.ChannelID,
			"user", i.Member.User.ID,
		),
	}

	switch i.Type {
	case discordgo.InteractionApplicationCommand:
		b.handleCommand(c)
	case discordgo.InteractionMessageComponent:
		b.handleComponent(c)
	default:
		c.Logger.Debug("ignored interaction", "type", i.Type)
	}
}

func (b *Bot) handleCommand(c *Context) {
	cmd, ok := b.commands[c.ApplicationCommandData().Name]
	if !ok {
		return
	}

	c.Logger = c.Logger.With("handler", cmd.Name)

	if missing := missingPermissions(c.AppPermissions, cmd.BotPermissions); missing != 0 {
		reply(c, permissionsResponse(missing))
		return
	}

	if cmd.Cooldown > 0 {
		key := cooldownKey{command: cmd.Name, userID: c.UserID()}

		if until, ok := b.cooldowns.take(key, cmd.Cooldown, time.Now()); !ok {
			reply(c, cooldownResponse(until))
			return
		}
	}

	b.run(c, cmd.Run)
}

func (b *Bot) handleComponent(c *Context) {
	if c.Message == nil {
		return
	}

	component, params, ok := b.components.find(c.MessageComponentData().CustomID)
	if !ok {
		return
	}

	c.params = params
	c.Logger = c.Logger.With("handler", component.ID)

	b.run(c, component.Run)
}

func (b *Bot) run(c *Context, handler func(c *Context) error) {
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

	c.Logger.Error("handler failed", "err", err)
	reply(c, failureResponse())
}

func reply(c *Context, r Response) {
	if err := c.Reply(r); err != nil {
		c.Logger.Warn("reply failed", "err", err)
	}
}

func permissionsResponse(missing int64) Response {
	content := fmt.Sprintf(
		"%s Preciso das permissões de %s aqui para usar este comando.",
		emoji.Perm,
		describePermissions(missing),
	)

	return Response{Content: content, Ephemeral: true}
}

func cooldownResponse(until time.Time) Response {
	content := fmt.Sprintf(
		"%s Calma! Você poderá usar este comando de novo <t:%d:R>.",
		emoji.Alert,
		until.Unix(),
	)

	return Response{Content: content, Ephemeral: true}
}

func shuttingDownResponse() Response {
	content := fmt.Sprintf("%s Estou reiniciando agora. Tente de novo em alguns instantes!", emoji.Alert)

	return Response{Content: content, Ephemeral: true}
}

func failureResponse() Response {
	content := fmt.Sprintf("%s Ops, algo deu errado do meu lado. Pode tentar de novo daqui a pouco?", emoji.Alert)

	return Response{Content: content, Ephemeral: true}
}
