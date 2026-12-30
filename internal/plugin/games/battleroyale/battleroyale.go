package battleroyale

import (
	"bytes"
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
	"github.com/alfhgp/bangboo/internal/text"
)

const (
	maxEmbedDescription = 4096
	saveTimeout         = 10 * time.Second
	resultTimeout       = 15 * time.Second
)

func New() *bangboo.Plugin {
	tracker := bangboo.NewTracker[*battle]()

	return &bangboo.Plugin{
		Name:     "battleroyale",
		Commands: []*bangboo.Command{battleRoyaleCommand(tracker)},
		Components: []*bangboo.Component{
			joinButton(tracker),
			startButton(tracker),
			cancelButton(tracker),
		},
	}
}

func battleRoyaleCommand(tracker *bangboo.Tracker[*battle]) *bangboo.Command {
	return &bangboo.Command{
		Name:           "battleroyale",
		Description:    "Entre na Arena e lute por sua vida!",
		BotPermissions: bangboo.SendFiles,
		Run: func(c *bangboo.Context) error {
			guild, err := c.Guild()
			if err != nil {
				return err
			}

			b := newBattle(options{
				ID:            c.ID,
				ChannelID:     c.ChannelID,
				HostID:        c.UserID(),
				HostName:      c.Member.DisplayName(),
				HostAvatarURL: c.Member.User.AvatarURL(""),
				BotName:       c.Session.State.User.Username,
				GuildName:     guild.Name,
			})

			if err := tracker.Add(b.ChannelID, b); err != nil {
				return c.Reply(busyResponse())
			}
			defer tracker.Remove(b.ChannelID)

			return play(c, b)
		},
	}
}

func joinButton(tracker *bangboo.Tracker[*battle]) *bangboo.Component {
	return &bangboo.Component{
		ID: "/battleroyale/join",
		Run: func(c *bangboo.Context) error {
			b, ok := findLobby(c, tracker)
			if !ok {
				return c.Ack()
			}

			b.Toggle(c.UserID())

			return c.Update(lobbyResponse(b))
		},
	}
}

func startButton(tracker *bangboo.Tracker[*battle]) *bangboo.Component {
	return &bangboo.Component{
		ID: "/battleroyale/start",
		Run: func(c *bangboo.Context) error {
			if b, ok := findLobby(c, tracker); ok {
				b.Start(c.UserID())
			}

			return c.Ack()
		},
	}
}

func cancelButton(tracker *bangboo.Tracker[*battle]) *bangboo.Component {
	return &bangboo.Component{
		ID: "/battleroyale/cancel",
		Run: func(c *bangboo.Context) error {
			if b, ok := findLobby(c, tracker); ok {
				b.Cancel(c.UserID())
			}

			return c.Ack()
		},
	}
}

func play(c *bangboo.Context, b *battle) error {
	started, err := runLobby(c, b)
	if err != nil || !started {
		return err
	}

	finished, err := runArena(c, b)
	if err != nil || !finished {
		return err
	}

	return finish(c, b)
}

func runLobby(c *bangboo.Context, b *battle) (bool, error) {
	if err := c.Reply(lobbyResponse(b)); err != nil {
		return false, fmt.Errorf("send lobby: %w", err)
	}

	outcome, err := b.Wait(c.Ctx)
	if err != nil {
		return false, closeLobby(c)
	}

	if outcome == outcomeCancelled || len(b.Players()) < minPlayers {
		return false, closeLobby(c)
	}

	if err := c.Edit(lobbyResponse(b)); err != nil && !discord.IsUnknownMessage(err) {
		return false, fmt.Errorf("lock lobby: %w", err)
	}

	return true, nil
}

func runArena(c *bangboo.Context, b *battle) (bool, error) {
	arena, err := c.SendLive(arenaResponse(b))
	if err != nil {
		return false, fmt.Errorf("send arena: %w", err)
	}
	defer func() {
		if err := arena.Close(); err != nil {
			c.Logger.Warn("close arena", "err", err)
		}
	}()

	delay := startDelay

	for !b.Finished() {
		if err := bangboo.Sleep(c.Ctx, delay); err != nil {
			return false, closeLobby(c)
		}

		delay = roundInterval

		b.Round()

		if err := arena.Update(arenaResponse(b)); err != nil {
			return false, fmt.Errorf("update arena: %w", err)
		}
	}

	if err := arena.Close(); err != nil {
		return false, fmt.Errorf("delete arena: %w", err)
	}

	return true, nil
}

func finish(c *bangboo.Context, b *battle) error {
	if err := bangboo.Sleep(c.Ctx, resultDelay); err != nil {
		c.Logger.Info("skip result delay", "err", err)
	}

	if err := c.Delete(); err != nil {
		return fmt.Errorf("delete lobby: %w", err)
	}

	saveErr := save(c, b)

	if err := sendResult(c, b); err != nil {
		return errors.Join(saveErr, fmt.Errorf("send result: %w", err))
	}

	return saveErr
}

func closeLobby(c *bangboo.Context) error {
	if err := c.Delete(); err != nil {
		return fmt.Errorf("delete lobby: %w", err)
	}

	return nil
}

func save(c *bangboo.Context, b *battle) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Ctx), saveTimeout)
	defer cancel()

	err := database.SaveBattle(ctx, c.DB, results(b.Scoreboard()))
	if err != nil {
		return fmt.Errorf("save battle: %w", err)
	}

	return nil
}

func sendResult(c *bangboo.Context, b *battle) error {
	embed := resultEmbed(b)

	ctx, cancel := context.WithTimeout(c.Ctx, resultTimeout)
	defer cancel()

	image, err := buildPodium(ctx, c, b)
	if err != nil {
		c.Logger.Warn("build podium", "err", err)

		_, err = c.Send(bangboo.Response{Embeds: []*discordgo.MessageEmbed{embed}})

		return err
	}

	embed.Image = &discordgo.MessageEmbedImage{URL: "attachment://podium.png"}

	_, err = c.Send(bangboo.Response{
		Embeds: []*discordgo.MessageEmbed{embed},
		Files: []*discordgo.File{
			{
				Name:        "podium.png",
				ContentType: "image/png",
				Reader:      bytes.NewReader(image),
			},
		},
	})

	return err
}

func findLobby(c *bangboo.Context, tracker *bangboo.Tracker[*battle]) (*battle, bool) {
	b, ok := tracker.Find(c.ChannelID)
	if !ok || c.OriginID() != b.ID {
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

func lobbyResponse(b *battle) bangboo.Response {
	players := b.Players()

	return bangboo.Response{
		Embeds:     []*discordgo.MessageEmbed{lobbyEmbed(b, players)},
		Components: lobbyComponents(b, players),
	}
}

func lobbyEmbed(b *battle, players []player) *discordgo.MessageEmbed {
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
		Title: fmt.Sprintf(
			"%s Jogadores: %d/%d",
			emoji.Swords,
			len(players),
			maxPlayers,
		),
		Description: fmt.Sprintf("%s\n\n-# %s", list, status),
		Color:       discord.EmbedColor,
		Footer: &discordgo.MessageEmbedFooter{
			Text:    fmt.Sprintf("Iniciada por %s.", b.HostName),
			IconURL: b.HostAvatarURL,
		},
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

func arenaResponse(b *battle) bangboo.Response {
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

	embed := &discordgo.MessageEmbed{
		Description: fmt.Sprintf(
			"%s\n\n-# %s - %s",
			log,
			text.Count(alive, "vivo", "vivos"),
			text.Count(dead, "morto", "mortos"),
		),
		Color: discord.EmbedColor,
	}

	return bangboo.Response{Embeds: []*discordgo.MessageEmbed{embed}}
}

func resultEmbed(b *battle) *discordgo.MessageEmbed {
	scoreboard := b.Scoreboard()

	lines := make([]string, 0, len(scoreboard))
	for _, player := range scoreboard {
		icon := emoji.Elim
		if player.IsAlive {
			icon = emoji.Crown
		}

		lines = append(lines, fmt.Sprintf(
			"%s <@%s> - %s",
			icon,
			player.UserID,
			killCount(player.Kills),
		))
	}

	title := fmt.Sprintf("## %s <@%s> venceu o Battle Royale!", emoji.Crown, scoreboard[0].UserID)
	summary := fmt.Sprintf(
		"### Placar\n%s\n\n-# %s participaram desta partida.",
		strings.Join(lines, "\n"),
		text.Count(len(scoreboard), "jogador", "jogadores"),
	)

	log := b.Log()
	description := fmt.Sprintf(
		"%s\n%s\n\n%s",
		title,
		strings.Join(log, "\n"),
		summary,
	)

	for len(log) > 0 && utf8.RuneCountInString(description) > maxEmbedDescription {
		log = log[1:]
		description = fmt.Sprintf(
			"%s\n%s\n\n%s",
			title,
			strings.Join(log, "\n"),
			summary,
		)
	}

	return &discordgo.MessageEmbed{
		Description: description,
		Color:       discord.EmbedColor,
	}
}

func killCount(kills int) string {
	return text.Count(kills, "abate", "abates")
}

func busyResponse() bangboo.Response {
	content := fmt.Sprintf(
		"%s Já existe um Battle Royale neste canal, espere ele acabar para começar outro.",
		emoji.Alert,
	)

	return bangboo.Response{Content: content, Ephemeral: true}
}
