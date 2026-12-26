package command

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/discord/emoji"
	"github.com/alfhgp/bangboo/internal/discord/reply"
)

type Router struct {
	logger     *slog.Logger
	commands   map[string]Command
	components map[string]Component
	listeners  []Listener
}

func NewRouter(logger *slog.Logger) *Router {
	return &Router{
		logger:     logger,
		commands:   make(map[string]Command),
		components: make(map[string]Component),
	}
}

func (r *Router) AddCommand(cmd Command) {
	if _, exists := r.commands[cmd.Name]; exists {
		panic(fmt.Sprintf("command %q registered twice", cmd.Name))
	}

	r.commands[cmd.Name] = cmd
}

func (r *Router) AddComponent(component Component) {
	if _, exists := r.components[component.ID]; exists {
		panic(fmt.Sprintf("component %q registered twice", component.ID))
	}

	r.components[component.ID] = component
}

func (r *Router) AddListener(listener Listener) {
	r.listeners = append(r.listeners, listener)
}

func (r *Router) Definitions() []*discordgo.ApplicationCommand {
	defs := make([]*discordgo.ApplicationCommand, 0, len(r.commands))
	for _, cmd := range r.commands {
		defs = append(defs, &discordgo.ApplicationCommand{
			Name:        cmd.Name,
			Description: cmd.Description,
			Options:     cmd.Options,
			Contexts:    &[]discordgo.InteractionContextType{discordgo.InteractionContextGuild},
		})
	}

	return defs
}

func (r *Router) HandleInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	switch i.Type {
	case discordgo.InteractionApplicationCommand:
		name := i.ApplicationCommandData().Name

		cmd, ok := r.commands[name]
		if !ok {
			r.logger.Warn("unknown command", "name", name)
			return
		}

		if missing := missingPermissions(i.AppPermissions, cmd.BotPermissions); missing != 0 {
			content := fmt.Sprintf("%s Preciso das permissões de %s aqui para usar este comando.", emoji.Perm, describePermissions(missing))

			if err := reply.Private(s, i, content); err != nil {
				r.logger.Error("reply missing permissions", "name", name, "err", err)
			}

			return
		}

		if err := cmd.Run(s, i); err != nil {
			r.logger.Error("command failed", "name", name, "err", err)
		}
	case discordgo.InteractionMessageComponent:
		customID := i.MessageComponentData().CustomID

		component, ok := r.findComponent(customID)
		if !ok {
			r.logger.Warn("unknown component", "custom_id", customID)
			return
		}

		if err := component.Run(s, i); err != nil {
			r.logger.Error("component failed", "custom_id", customID, "err", err)
		}
	}
}

func (r *Router) HandleMessage(s *discordgo.Session, m *discordgo.MessageCreate) {
	for _, listener := range r.listeners {
		listener(s, m)
	}
}

func (r *Router) findComponent(customID string) (Component, bool) {
	id := customID

	for {
		if component, ok := r.components[id]; ok {
			return component, true
		}

		i := strings.LastIndex(id, ":")
		if i < 0 {
			return Component{}, false
		}

		id = id[:i]
	}
}
