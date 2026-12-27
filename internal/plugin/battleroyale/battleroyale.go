package battleroyale

import (
	"context"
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

const messagesBeforeResend = 7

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
	Run: func(c *bangboo.Context) error {
		guild, err := c.Session.State.Guild(c.GuildID)
		if err != nil {
			return fmt.Errorf("find guild: %w", err)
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

		outcome := b.Wait()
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
			time.Sleep(delay)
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

		time.Sleep(resultDelay)

		if err := c.Delete(); err != nil && !discord.IsUnknownMessage(err) {
			return fmt.Errorf("delete lobby: %w", err)
		}

		err = database.SaveBattle(context.Background(), c.DB, b.ChannelID, b.HostID, results(b.Scoreboard()))
		if err != nil {
			return fmt.Errorf("save battle: %w", err)
		}

		_, err = c.Session.ChannelMessageSendEmbed(c.ChannelID, resultEmbed(b))
		if err != nil {
			return fmt.Errorf("send result: %w", err)
		}

		return nil
	},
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
	if m.Author.ID == s.State.User.ID {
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

	for utf8.RuneCountInString(description) > 4096 {
		log = log[1:]
		description = fmt.Sprintf("%s\n%s\n\n%s", title, strings.Join(log, "\n"), summary)
	}

	return &discordgo.MessageEmbed{
		Description: description,
		Color:       discord.EmbedColor,
	}
}
