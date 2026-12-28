package race

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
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
	animalsPerRow        = 5
	maxMessageLength     = 2000
	messagesBeforeResend = 7
	commandCooldown      = 15 * time.Second
	podiumTimeout        = 15 * time.Second
	saveTimeout          = 10 * time.Second
)

var Plugin = &bangboo.Plugin{
	Name:       "race",
	Commands:   []*bangboo.Command{raceCommand},
	Components: []*bangboo.Component{joinButton, startButton, cancelButton},
	Events:     []any{countMessages},
}

var tracker = bangboo.NewTracker[*race]()

var (
	minRunnersOption  = float64(minRunners)
	minDistanceOption = float64(1)
)

var raceCommand = &bangboo.Command{
	Name:        "corrida",
	Description: "Corra com animais e boa sorte!",
	Options: []*discordgo.ApplicationCommandOption{
		{
			Name:        "jogadores",
			Description: fmt.Sprintf("Limite de jogadores nesta partida (%d~%d)", minRunners, maxRunners),
			Type:        discordgo.ApplicationCommandOptionInteger,
			MinValue:    &minRunnersOption,
			MaxValue:    maxRunners,
		},
		{
			Name:        "distância",
			Description: fmt.Sprintf("Distância a ser percorrida (1~%d)", maxDistance),
			Type:        discordgo.ApplicationCommandOptionInteger,
			MinValue:    &minDistanceOption,
			MaxValue:    maxDistance,
		},
	},
	BotPermissions: discordgo.PermissionViewChannel |
		discordgo.PermissionSendMessages |
		discordgo.PermissionEmbedLinks |
		discordgo.PermissionAttachFiles,
	Cooldown: commandCooldown,
	Run: func(c *bangboo.Context) error {
		r := newRace(options{
			ID:         c.ID,
			ChannelID:  c.ChannelID,
			HostID:     c.Member.User.ID,
			MaxRunners: c.Int("jogadores", maxRunners),
			Goal:       c.Int("distância", maxDistance),
		})

		if err := tracker.Add(r.ChannelID, r); err != nil {
			return c.Reply(bangboo.Response{
				Content:   fmt.Sprintf("%s Já existe uma corrida neste canal, espere ela acabar para começar outra.", emoji.Alert),
				Ephemeral: true,
			})
		}
		defer tracker.Remove(r.ChannelID)

		footer := lobbyFooter(c.Member, r.Goal)

		err := c.Reply(bangboo.Response{
			Embeds:     []*discordgo.MessageEmbed{lobbyEmbed(r, nil, footer)},
			Components: lobbyComponents(r, nil),
		})
		if err != nil {
			return fmt.Errorf("send lobby: %w", err)
		}

		outcome, err := r.Wait(c.Ctx)
		if err != nil {
			return interrupt(c, "")
		}

		runners := r.Runners()

		if outcome == outcomeCancelled || len(runners) < minRunners {
			if err := c.Delete(); err != nil && !discord.IsUnknownMessage(err) {
				return fmt.Errorf("delete lobby: %w", err)
			}

			if outcome == outcomeCancelled {
				return nil
			}

			content := fmt.Sprintf("%s Quantidade de corredores insuficiente. Corrida cancelada.", emoji.Info)

			_, err = c.Session.ChannelMessageSend(c.ChannelID, content)
			if err != nil {
				return fmt.Errorf("send not enough players: %w", err)
			}

			return nil
		}

		err = c.Edit(bangboo.Response{
			Embeds:     []*discordgo.MessageEmbed{lobbyEmbed(r, runners, footer)},
			Components: lobbyComponents(r, runners),
		})
		if err != nil && !discord.IsUnknownMessage(err) {
			return fmt.Errorf("lock lobby: %w", err)
		}

		r.ResetMessages()

		track, err := c.Session.ChannelMessageSend(c.ChannelID, trackContent(r.Ranking()))
		if err != nil {
			return fmt.Errorf("send track: %w", err)
		}

		for !r.Finished() {
			if err := bangboo.Sleep(c.Ctx, tickInterval); err != nil {
				return interrupt(c, track.ID)
			}

			r.Advance()

			content := trackContent(r.Ranking())

			if r.Messages() < messagesBeforeResend {
				_, err := c.Session.ChannelMessageEdit(c.ChannelID, track.ID, content)
				if err == nil {
					continue
				}

				if !discord.IsUnknownMessage(err) {
					return fmt.Errorf("update track: %w", err)
				}
			} else {
				r.ResetMessages()

				if err := c.Session.ChannelMessageDelete(c.ChannelID, track.ID); err != nil && !discord.IsUnknownMessage(err) {
					return fmt.Errorf("delete track: %w", err)
				}
			}

			track, err = c.Session.ChannelMessageSend(c.ChannelID, content)
			if err != nil {
				return fmt.Errorf("resend track: %w", err)
			}
		}

		if err := c.Session.ChannelMessageDelete(c.ChannelID, track.ID); err != nil && !discord.IsUnknownMessage(err) {
			return fmt.Errorf("delete track: %w", err)
		}

		if err := c.Delete(); err != nil && !discord.IsUnknownMessage(err) {
			return fmt.Errorf("delete lobby: %w", err)
		}

		ranking := r.Ranking()

		saveErr := save(c, r, ranking)

		ctx, cancel := context.WithTimeout(c.Ctx, podiumTimeout)
		defer cancel()

		podiumImage, err := buildPodium(ctx, c.Session, c.GuildID, ranking)
		if err != nil {
			c.Logger.Warn("build podium", "err", err)

			if _, err := c.Session.ChannelMessageSendEmbed(c.ChannelID, resultEmbed(ranking)); err != nil {
				return errors.Join(saveErr, fmt.Errorf("send result: %w", err))
			}

			return saveErr
		}

		_, err = c.Session.ChannelMessageSendComplex(c.ChannelID, &discordgo.MessageSend{
			Embeds: []*discordgo.MessageEmbed{
				{
					Image: &discordgo.MessageEmbedImage{URL: "attachment://podium.png"},
					Color: discord.EmbedColor,
				},
			},
			Files: []*discordgo.File{
				{
					Name:        "podium.png",
					ContentType: "image/png",
					Reader:      bytes.NewReader(podiumImage),
				},
			},
		})
		if err != nil {
			return errors.Join(saveErr, fmt.Errorf("send result: %w", err))
		}

		return saveErr
	},
}

func save(c *bangboo.Context, r *race, ranking []runner) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Ctx), saveTimeout)
	defer cancel()

	if err := database.SaveRace(ctx, c.DB, r.ChannelID, r.HostID, results(ranking)); err != nil {
		return fmt.Errorf("save race: %w", err)
	}

	return nil
}

func interrupt(c *bangboo.Context, trackID string) error {
	if trackID != "" {
		if err := c.Session.ChannelMessageDelete(c.ChannelID, trackID); err != nil && !discord.IsUnknownMessage(err) {
			c.Logger.Warn("delete track", "err", err)
		}
	}

	if err := c.Delete(); err != nil && !discord.IsUnknownMessage(err) {
		c.Logger.Warn("delete lobby", "err", err)
	}

	content := fmt.Sprintf("%s A corrida foi interrompida porque precisei reiniciar. Desculpe!", emoji.Alert)

	if _, err := c.Session.ChannelMessageSend(c.ChannelID, content); err != nil {
		return fmt.Errorf("send interruption: %w", err)
	}

	return nil
}

var joinButton = &bangboo.Component{
	ID: "/race/join/:position",
	Run: func(c *bangboo.Context) error {
		r, ok := findLobby(c)
		if !ok {
			return c.Ack()
		}

		position, err := strconv.Atoi(c.Param("position"))
		if err != nil {
			return c.Ack()
		}

		err = r.Join(c.Member.User.ID, position)

		isIgnorable := errors.Is(err, errAnimalTaken) || errors.Is(err, errLocked) || errors.Is(err, errInvalidAnimal)
		if err != nil && !isIgnorable {
			return fmt.Errorf("join race: %w", err)
		}

		var footer *discordgo.MessageEmbedFooter
		if len(c.Message.Embeds) > 0 {
			footer = c.Message.Embeds[0].Footer
		}

		runners := r.Runners()

		return c.Update(bangboo.Response{
			Embeds:     []*discordgo.MessageEmbed{lobbyEmbed(r, runners, footer)},
			Components: lobbyComponents(r, runners),
		})
	},
}

var startButton = &bangboo.Component{
	ID: "/race/start",
	Run: func(c *bangboo.Context) error {
		if r, ok := findLobby(c); ok {
			r.Start(c.Member.User.ID)
		}

		return c.Ack()
	},
}

var cancelButton = &bangboo.Component{
	ID: "/race/cancel",
	Run: func(c *bangboo.Context) error {
		if r, ok := findLobby(c); ok {
			r.Cancel(c.Member.User.ID)
		}

		return c.Ack()
	},
}

func countMessages(s *discordgo.Session, m *discordgo.MessageCreate) {
	hasAuthor := m.Author != nil && s.State.User != nil
	if !hasAuthor || m.Author.ID == s.State.User.ID {
		return
	}

	if r, ok := tracker.Find(m.ChannelID); ok {
		r.CountMessage()
	}
}

func findLobby(c *bangboo.Context) (*race, bool) {
	r, ok := tracker.Find(c.ChannelID)
	lobby := c.Message.InteractionMetadata

	isCurrentLobby := ok && lobby != nil && lobby.ID == r.ID
	if !isCurrentLobby {
		return nil, false
	}

	return r, true
}

func results(ranking []runner) []database.RaceRunner {
	runners := make([]database.RaceRunner, 0, len(ranking))

	for i, runner := range ranking {
		var wins, podiums int

		if i == 0 {
			wins = 1
		}

		if i < podiumSize {
			podiums = 1
		}

		runners = append(runners, database.RaceRunner{MemberID: runner.UserID, Wins: wins, Podiums: podiums})
	}

	return runners
}

func lobbyEmbed(r *race, runners []runner, footer *discordgo.MessageEmbedFooter) *discordgo.MessageEmbed {
	list := "Ninguém escolheu um animal ainda."

	if len(runners) > 0 {
		lines := make([]string, 0, len(runners))
		for _, runner := range runners {
			lines = append(lines, fmt.Sprintf("%s <@%s>", runner.Animal, runner.UserID))
		}

		list = strings.Join(lines, "\n")
	}

	status := fmt.Sprintf("Começa <t:%d:R>.", r.StartsAt.Unix())
	if r.IsLocked() {
		status = "A corrida começou!"
	}

	return &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("%s Corredores: %d/%d", emoji.Flag, len(runners), r.MaxRunners),
		Description: fmt.Sprintf("%s\n\n-# %s", list, status),
		Color:       discord.EmbedColor,
		Footer:      footer,
	}
}

func resultEmbed(ranking []runner) *discordgo.MessageEmbed {
	medals := []string{"🥇", "🥈", "🥉"}
	top := ranking[:min(len(ranking), podiumSize)]

	lines := make([]string, 0, len(top))
	for i, runner := range top {
		lines = append(lines, fmt.Sprintf(
			"%s %s <@%s> - %.2f",
			medals[i],
			runner.Animal,
			runner.UserID,
			float64(runner.Progress)/10,
		))
	}

	return &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("%s Resultado da corrida", emoji.Podium),
		Description: strings.Join(lines, "\n"),
		Color:       discord.EmbedColor,
	}
}

func trackContent(ranking []runner) string {
	var track strings.Builder

	for _, runner := range ranking {
		line := fmt.Sprintf("%.2f %s%s\n", float64(runner.Progress)/10, strings.Repeat(".", runner.Progress), runner.Animal)

		if utf8.RuneCountInString(track.String()+line) > maxMessageLength {
			break
		}

		track.WriteString(line)
	}

	return track.String()
}

func buildPodium(ctx context.Context, s *discordgo.Session, guildID string, ranking []runner) ([]byte, error) {
	top := ranking[:min(len(ranking), podiumSize)]
	places := make([]podiumPlace, 0, len(top))

	for _, runner := range top {
		member, err := s.GuildMember(guildID, runner.UserID, discordgo.WithContext(ctx))
		if err != nil {
			return nil, fmt.Errorf("fetch podium member: %w", err)
		}

		avatar, err := discord.FetchAvatar(ctx, s, member, "256")
		if err != nil {
			return nil, err
		}

		places = append(places, podiumPlace{
			Name:   member.DisplayName(),
			Score:  fmt.Sprintf("%.2f", float64(runner.Progress)/10),
			Avatar: avatar,
		})
	}

	return renderPodium(places)
}

func lobbyFooter(host *discordgo.Member, goal int) *discordgo.MessageEmbedFooter {
	return &discordgo.MessageEmbedFooter{
		Text:    fmt.Sprintf("Iniciada por %s. Distância: %d", host.DisplayName(), goal),
		IconURL: host.User.AvatarURL(""),
	}
}

func lobbyComponents(r *race, runners []runner) []discordgo.MessageComponent {
	if r.IsLocked() {
		return []discordgo.MessageComponent{}
	}

	taken := make(map[string]bool, len(runners))
	for _, runner := range runners {
		taken[runner.Animal] = true
	}

	hasEnoughRunners := len(runners) >= minRunners

	startLabel := "Iniciar"
	if !hasEnoughRunners {
		startLabel = fmt.Sprintf("Iniciar %d/%d", len(runners), minRunners)
	}

	rows := make([]discordgo.MessageComponent, 0, len(r.Animals)/animalsPerRow+1)

	for row := range slices.Chunk(r.Animals, animalsPerRow) {
		buttons := make([]discordgo.MessageComponent, 0, len(row))

		for _, animal := range row {
			position := len(rows)*animalsPerRow + len(buttons)

			buttons = append(buttons, discordgo.Button{
				CustomID: fmt.Sprintf("/race/join/%d", position),
				Emoji:    &discordgo.ComponentEmoji{Name: animal},
				Style:    discordgo.SecondaryButton,
				Disabled: taken[animal],
			})
		}

		rows = append(rows, discordgo.ActionsRow{Components: buttons})
	}

	rows = append(rows, discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.Button{
				CustomID: "/race/start",
				Label:    startLabel,
				Style:    discordgo.SuccessButton,
				Disabled: !hasEnoughRunners,
				Emoji:    emoji.Check.Component(),
			},
			discordgo.Button{
				CustomID: "/race/cancel",
				Label:    "Cancelar",
				Style:    discordgo.DangerButton,
				Emoji:    emoji.Cross.Component(),
			},
		},
	})

	return rows
}
