package battleroyale

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/bangboo"
	"github.com/alfhgp/bangboo/internal/database"
	"github.com/alfhgp/bangboo/internal/discord"
	"github.com/alfhgp/bangboo/internal/discord/emoji"
)

const (
	messagesBeforeResend = 7
	maxEmbedDescription  = 4096
	commandCooldown      = 15 * time.Second
	saveTimeout          = 10 * time.Second
)

var Plugin = &bangboo.Plugin{
	Name:       "battleroyale",
	Commands:   []*bangboo.Command{battleRoyaleCommand},
	Components: []*bangboo.Component{joinButton, startButton, cancelButton},
	Events:     []any{countMessages},
}

var tracker = bangboo.NewTracker[*battle]()

var battleRoyaleCommand = &bangboo.Command{
	Name:           "battleroyale",
	Description:    "Entre na Arena e lute por sua vida!",
	BotPermissions: discordgo.PermissionViewChannel | discordgo.PermissionSendMessages | discordgo.PermissionEmbedLinks,
	Cooldown:       commandCooldown,
	Run: func(c *bangboo.Context) error {
		guild, err := findGuild(c)
		if err != nil {
			return err
		}

		b := newBattle(options{
			ID:        c.ID,
			ChannelID: c.ChannelID,
			HostID:    c.Member.User.ID,
			BotName:   c.Session.State.User.Username,
			GuildName: guild.Name,
		})

		if err := tracker.Add(b.ChannelID, b); err != nil {
			return c.Reply(bangboo.Response{
				Content:   fmt.Sprintf("%s Já existe um Battle Royale neste canal, espere ele acabar para começar outro.", emoji.Alert),
				Ephemeral: true,
			})
		}
		defer tracker.Remove(b.ChannelID)

		footer := lobbyFooter(c.Member)

		err = c.Reply(bangboo.Response{
			Embeds:     []*discordgo.MessageEmbed{lobbyEmbed(b, nil, footer)},
			Components: lobbyComponents(b, nil),
		})
		if err != nil {
			return fmt.Errorf("send lobby: %w", err)
		}

		outcome, err := b.Wait(c.Ctx)
		if err != nil {
			return interrupt(c, "")
		}

		players := b.Players()

		if outcome == outcomeCancelled || len(players) < minPlayers {
			if err := c.Delete(); err != nil && !discord.IsUnknownMessage(err) {
				return fmt.Errorf("delete lobby: %w", err)
			}

			if outcome == outcomeCancelled {
				return nil
			}

			content := fmt.Sprintf("%s Quantidade de jogadores insuficiente. Battle Royale cancelado.", emoji.Info)

			_, err = c.Session.ChannelMessageSend(c.ChannelID, content)
			if err != nil {
				return fmt.Errorf("send not enough players: %w", err)
			}

			return nil
		}

		err = c.Edit(bangboo.Response{
			Embeds:     []*discordgo.MessageEmbed{lobbyEmbed(b, players, footer)},
			Components: lobbyComponents(b, players),
		})
		if err != nil && !discord.IsUnknownMessage(err) {
			return fmt.Errorf("lock lobby: %w", err)
		}

		b.ResetMessages()

		arena, err := c.Session.ChannelMessageSendEmbed(c.ChannelID, arenaEmbed(b))
		if err != nil {
			return fmt.Errorf("send arena: %w", err)
		}

		delay := startDelay

		for !b.Finished() {
			if err := bangboo.Sleep(c.Ctx, delay); err != nil {
				return interrupt(c, arena.ID)
			}

			delay = roundInterval

			b.Round()

			embed := arenaEmbed(b)

			if b.Messages() < messagesBeforeResend {
				_, err := c.Session.ChannelMessageEditEmbed(c.ChannelID, arena.ID, embed)
				if err == nil {
					continue
				}

				if !discord.IsUnknownMessage(err) {
					return fmt.Errorf("update arena: %w", err)
				}
			} else {
				b.ResetMessages()

				if err := c.Session.ChannelMessageDelete(c.ChannelID, arena.ID); err != nil && !discord.IsUnknownMessage(err) {
					return fmt.Errorf("delete arena: %w", err)
				}
			}

			arena, err = c.Session.ChannelMessageSendEmbed(c.ChannelID, embed)
			if err != nil {
				return fmt.Errorf("resend arena: %w", err)
			}
		}

		if err := c.Session.ChannelMessageDelete(c.ChannelID, arena.ID); err != nil && !discord.IsUnknownMessage(err) {
			return fmt.Errorf("delete arena: %w", err)
		}

		if err := bangboo.Sleep(c.Ctx, resultDelay); err != nil {
			c.Logger.Info("skip result delay", "err", err)
		}

		if err := c.Delete(); err != nil && !discord.IsUnknownMessage(err) {
			return fmt.Errorf("delete lobby: %w", err)
		}

		saveErr := save(c, b)

		if _, err := c.Session.ChannelMessageSendEmbed(c.ChannelID, resultEmbed(b)); err != nil {
			return errors.Join(saveErr, fmt.Errorf("send result: %w", err))
		}

		return saveErr
	},
}

func findGuild(c *bangboo.Context) (*discordgo.Guild, error) {
	if guild, err := c.Session.State.Guild(c.GuildID); err == nil {
		return guild, nil
	}

	guild, err := c.Session.Guild(c.GuildID, discordgo.WithContext(c.Ctx))
	if err != nil {
		return nil, fmt.Errorf("fetch guild: %w", err)
	}

	return guild, nil
}

func save(c *bangboo.Context, b *battle) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Ctx), saveTimeout)
	defer cancel()

	if err := database.SaveBattle(ctx, c.DB, b.ChannelID, b.HostID, results(b.Scoreboard())); err != nil {
		return fmt.Errorf("save battle: %w", err)
	}

	return nil
}

func interrupt(c *bangboo.Context, arenaID string) error {
	if arenaID != "" {
		if err := c.Session.ChannelMessageDelete(c.ChannelID, arenaID); err != nil && !discord.IsUnknownMessage(err) {
			c.Logger.Warn("delete arena", "err", err)
		}
	}

	if err := c.Delete(); err != nil && !discord.IsUnknownMessage(err) {
		c.Logger.Warn("delete lobby", "err", err)
	}

	content := fmt.Sprintf("%s O Battle Royale foi interrompido porque precisei reiniciar. Desculpe!", emoji.Alert)

	if _, err := c.Session.ChannelMessageSend(c.ChannelID, content); err != nil {
		return fmt.Errorf("send interruption: %w", err)
	}

	return nil
}

var joinButton = &bangboo.Component{
	ID: "/battleroyale/join",
	Run: func(c *bangboo.Context) error {
		b, ok := findLobby(c)
		if !ok {
			return c.Ack()
		}

		b.Toggle(c.Member.User.ID)

		var footer *discordgo.MessageEmbedFooter
		if len(c.Message.Embeds) > 0 {
			footer = c.Message.Embeds[0].Footer
		}

		players := b.Players()

		return c.Update(bangboo.Response{
			Embeds:     []*discordgo.MessageEmbed{lobbyEmbed(b, players, footer)},
			Components: lobbyComponents(b, players),
		})
	},
}

var startButton = &bangboo.Component{
	ID: "/battleroyale/start",
	Run: func(c *bangboo.Context) error {
		if b, ok := findLobby(c); ok {
			b.Start(c.Member.User.ID)
		}

		return c.Ack()
	},
}

var cancelButton = &bangboo.Component{
	ID: "/battleroyale/cancel",
	Run: func(c *bangboo.Context) error {
		if b, ok := findLobby(c); ok {
			b.Cancel(c.Member.User.ID)
		}

		return c.Ack()
	},
}

func countMessages(s *discordgo.Session, m *discordgo.MessageCreate) {
	hasAuthor := m.Author != nil && s.State.User != nil
	if !hasAuthor || m.Author.ID == s.State.User.ID {
		return
	}

	if b, ok := tracker.Find(m.ChannelID); ok {
		b.CountMessage()
	}
}

func findLobby(c *bangboo.Context) (*battle, bool) {
	b, ok := tracker.Find(c.ChannelID)
	lobby := c.Message.InteractionMetadata

	isCurrentLobby := ok && lobby != nil && lobby.ID == b.ID
	if !isCurrentLobby {
		return nil, false
	}

	return b, true
}

func results(scoreboard []player) []database.BattlePlayer {
	players := make([]database.BattlePlayer, 0, len(scoreboard))

	for _, player := range scoreboard {
		var wins, deaths int

		if player.IsAlive {
			wins = 1
		} else {
			deaths = 1
		}

		players = append(players, database.BattlePlayer{
			MemberID: player.UserID,
			Wins:     wins,
			Kills:    player.Kills,
			Deaths:   deaths,
		})
	}

	return players
}

func lobbyEmbed(b *battle, players []player, footer *discordgo.MessageEmbedFooter) *discordgo.MessageEmbed {
	list := "Ninguém entrou ainda."

	if len(players) > 0 {
		mentions := make([]string, 0, len(players))
		for _, player := range players {
			mentions = append(mentions, fmt.Sprintf("<@%s>", player.UserID))
		}

		list = strings.Join(mentions, ", ")
	}

	status := fmt.Sprintf("Começa <t:%d:R>.", b.StartsAt().Unix())
	if b.IsLocked() {
		status = "A batalha começou!"
	}

	return &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("%s Jogadores: %d/%d", emoji.Swords, len(players), maxPlayers),
		Description: fmt.Sprintf("%s\n\n-# %s", list, status),
		Color:       discord.EmbedColor,
		Footer:      footer,
	}
}

func lobbyFooter(host *discordgo.Member) *discordgo.MessageEmbedFooter {
	return &discordgo.MessageEmbedFooter{
		Text:    fmt.Sprintf("Iniciada por %s.", host.DisplayName()),
		IconURL: host.User.AvatarURL(""),
	}
}

func lobbyComponents(b *battle, players []player) []discordgo.MessageComponent {
	if b.IsLocked() {
		return []discordgo.MessageComponent{}
	}

	hasEnoughPlayers := len(players) >= minPlayers

	startLabel := "Iniciar"
	if !hasEnoughPlayers {
		startLabel = fmt.Sprintf("Iniciar %d/%d", len(players), minPlayers)
	}

	return []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{
					CustomID: "/battleroyale/join",
					Label:    "Entrar / Sair",
					Style:    discordgo.SecondaryButton,
					Emoji:    emoji.Sword.Component(),
				},
				discordgo.Button{
					CustomID: "/battleroyale/start",
					Label:    startLabel,
					Style:    discordgo.SuccessButton,
					Disabled: !hasEnoughPlayers,
					Emoji:    emoji.Check.Component(),
				},
				discordgo.Button{
					CustomID: "/battleroyale/cancel",
					Label:    "Cancelar",
					Style:    discordgo.DangerButton,
					Emoji:    emoji.Cross.Component(),
				},
			},
		},
	}
}

func arenaEmbed(b *battle) *discordgo.MessageEmbed {
	log := fmt.Sprintf("%s Os jogadores estão entrando na arena...", emoji.Swords)
	if lines := b.Log(); len(lines) > 0 {
		log = strings.Join(lines, "\n")
	}

	alive, dead := 0, 0
	for _, player := range b.Players() {
		if player.IsAlive {
			alive++
		} else {
			dead++
		}
	}

	aliveLabel := "vivos"
	if alive == 1 {
		aliveLabel = "vivo"
	}

	deadLabel := "mortos"
	if dead == 1 {
		deadLabel = "morto"
	}

	return &discordgo.MessageEmbed{
		Description: fmt.Sprintf("%s\n\n-# %d %s - %d %s", log, alive, aliveLabel, dead, deadLabel),
		Color:       discord.EmbedColor,
	}
}

func resultEmbed(b *battle) *discordgo.MessageEmbed {
	scoreboard := b.Scoreboard()

	lines := make([]string, 0, len(scoreboard))
	for _, player := range scoreboard {
		killsLabel := "abates"
		if player.Kills == 1 {
			killsLabel = "abate"
		}

		icon := emoji.Elim
		if player.IsAlive {
			icon = emoji.Crown
		}

		lines = append(lines, fmt.Sprintf("%s <@%s> - %d %s", icon, player.UserID, player.Kills, killsLabel))
	}

	title := fmt.Sprintf("## %s <@%s> venceu o Battle Royale!", emoji.Crown, scoreboard[0].UserID)
	summary := fmt.Sprintf(
		"### Placar\n%s\n\n-# %d jogadores participaram desta partida.",
		strings.Join(lines, "\n"),
		len(scoreboard),
	)

	log := b.Log()
	description := fmt.Sprintf("%s\n%s\n\n%s", title, strings.Join(log, "\n"), summary)

	for len(log) > 0 && utf8.RuneCountInString(description) > maxEmbedDescription {
		log = log[1:]
		description = fmt.Sprintf("%s\n%s\n\n%s", title, strings.Join(log, "\n"), summary)
	}

	return &discordgo.MessageEmbed{
		Description: description,
		Color:       discord.EmbedColor,
	}
}
