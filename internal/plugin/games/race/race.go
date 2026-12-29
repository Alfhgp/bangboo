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
	animalsPerRow    = 5
	maxMessageLength = 2000
	saveTimeout      = 10 * time.Second
	resultTimeout    = 15 * time.Second
)

var (
	minRunnersOption  = float64(minRunners)
	minDistanceOption = float64(1)
)

func New() *bangboo.Plugin {
	tracker := bangboo.NewTracker[*race]()

	return &bangboo.Plugin{
		Name:     "race",
		Commands: []*bangboo.Command{raceCommand(tracker)},
		Components: []*bangboo.Component{
			joinButton(tracker),
			startButton(tracker),
			cancelButton(tracker),
		},
	}
}

func raceCommand(tracker *bangboo.Tracker[*race]) *bangboo.Command {
	return &bangboo.Command{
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
		BotPermissions: bangboo.SendFiles,
		Run: func(c *bangboo.Context) error {
			maxRunnersOption := c.Int("jogadores", maxRunners)
			goalOption := c.Int("distância", maxDistance)

			r := newRace(options{
				ID:            c.ID,
				ChannelID:     c.ChannelID,
				HostID:        c.UserID(),
				HostName:      c.Member.DisplayName(),
				HostAvatarURL: c.Member.User.AvatarURL(""),
				MaxRunners:    max(minRunners, min(maxRunnersOption, maxRunners)),
				Goal:          max(1, min(goalOption, maxDistance)),
			})

			if err := tracker.Add(r.ChannelID, r); err != nil {
				return c.Reply(busyResponse())
			}
			defer tracker.Remove(r.ChannelID)

			return play(c, r)
		},
	}
}

func joinButton(tracker *bangboo.Tracker[*race]) *bangboo.Component {
	return &bangboo.Component{
		ID: "/race/join/:position",
		Run: func(c *bangboo.Context) error {
			r, ok := findLobby(c, tracker)
			if !ok {
				return c.Ack()
			}

			position, err := strconv.Atoi(c.Param("position"))
			if err != nil {
				return c.Ack()
			}

			err = r.Join(c.UserID(), position)

			isIgnorable := errors.Is(err, errAnimalTaken) || errors.Is(err, errLocked) || errors.Is(err, errInvalidAnimal)
			if err != nil && !isIgnorable {
				return fmt.Errorf("join race: %w", err)
			}

			return c.Update(lobbyResponse(r))
		},
	}
}

func startButton(tracker *bangboo.Tracker[*race]) *bangboo.Component {
	return &bangboo.Component{
		ID: "/race/start",
		Run: func(c *bangboo.Context) error {
			if r, ok := findLobby(c, tracker); ok {
				r.Start(c.UserID())
			}

			return c.Ack()
		},
	}
}

func cancelButton(tracker *bangboo.Tracker[*race]) *bangboo.Component {
	return &bangboo.Component{
		ID: "/race/cancel",
		Run: func(c *bangboo.Context) error {
			if r, ok := findLobby(c, tracker); ok {
				r.Cancel(c.UserID())
			}

			return c.Ack()
		},
	}
}

func play(c *bangboo.Context, r *race) error {
	started, err := runLobby(c, r)
	if err != nil || !started {
		return err
	}

	finished, err := runTrack(c, r)
	if err != nil || !finished {
		return err
	}

	return finish(c, r)
}

func runLobby(c *bangboo.Context, r *race) (bool, error) {
	if err := c.Reply(lobbyResponse(r)); err != nil {
		return false, fmt.Errorf("send lobby: %w", err)
	}

	outcome, err := r.Wait(c.Ctx)
	if err != nil {
		return false, closeLobby(c)
	}

	if outcome == outcomeCancelled || len(r.Runners()) < minRunners {
		return false, closeLobby(c)
	}

	if err := c.Edit(lobbyResponse(r)); err != nil && !discord.IsUnknownMessage(err) {
		return false, fmt.Errorf("lock lobby: %w", err)
	}

	return true, nil
}

func runTrack(c *bangboo.Context, r *race) (bool, error) {
	track, err := c.SendLive(trackResponse(r.Ranking()))
	if err != nil {
		return false, fmt.Errorf("send track: %w", err)
	}
	defer func() {
		if err := track.Close(); err != nil {
			c.Logger.Warn("close track", "err", err)
		}
	}()

	for !r.Finished() {
		if err := bangboo.Sleep(c.Ctx, tickInterval); err != nil {
			return false, closeLobby(c)
		}

		r.Advance()

		if err := track.Update(trackResponse(r.Ranking())); err != nil {
			return false, fmt.Errorf("update track: %w", err)
		}
	}

	if err := track.Close(); err != nil {
		return false, fmt.Errorf("delete track: %w", err)
	}

	return true, nil
}

func finish(c *bangboo.Context, r *race) error {
	if err := c.Delete(); err != nil {
		return fmt.Errorf("delete lobby: %w", err)
	}

	ranking := r.Ranking()
	saveErr := save(c, r, ranking)

	if err := sendResult(c, ranking); err != nil {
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

func save(c *bangboo.Context, r *race, ranking []runner) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Ctx), saveTimeout)
	defer cancel()

	err := database.SaveRace(ctx, c.DB, r.ChannelID, r.HostID, results(ranking))
	if err != nil {
		return fmt.Errorf("save race: %w", err)
	}

	return nil
}

func sendResult(c *bangboo.Context, ranking []runner) error {
	ctx, cancel := context.WithTimeout(c.Ctx, resultTimeout)
	defer cancel()

	image, err := buildPodium(ctx, c, ranking)
	if err != nil {
		c.Logger.Warn("build podium", "err", err)

		_, err = c.Send(bangboo.Response{Embeds: []*discordgo.MessageEmbed{resultEmbed(ranking)}})

		return err
	}

	_, err = c.Send(bangboo.Response{
		Embeds: []*discordgo.MessageEmbed{
			{
				Image: &discordgo.MessageEmbedImage{URL: "attachment://podium.png"},
				Color: discord.EmbedColor,
			},
		},
		Files: []*discordgo.File{
			{Name: "podium.png", ContentType: "image/png", Reader: bytes.NewReader(image)},
		},
	})

	return err
}

func findLobby(c *bangboo.Context, tracker *bangboo.Tracker[*race]) (*race, bool) {
	r, ok := tracker.Find(c.ChannelID)
	if !ok || c.OriginID() != r.ID {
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

func lobbyResponse(r *race) bangboo.Response {
	runners := r.Runners()

	return bangboo.Response{
		Embeds:     []*discordgo.MessageEmbed{lobbyEmbed(r, runners)},
		Components: lobbyComponents(r, runners),
	}
}

func lobbyEmbed(r *race, runners []runner) *discordgo.MessageEmbed {
	list := "Ninguém escolheu um animal ainda."

	if len(runners) > 0 {
		lines := make([]string, 0, len(runners))
		for _, runner := range runners {
			lines = append(lines, fmt.Sprintf("%s <@%s>", runner.Animal, runner.UserID))
		}

		list = strings.Join(lines, "\n")
	}

	status := fmt.Sprintf("Começa <t:%d:R>.", r.StartsAt().Unix())
	if r.IsLocked() {
		status = "A corrida começou!"
	}

	return &discordgo.MessageEmbed{
		Title: fmt.Sprintf(
			"%s Corredores: %d/%d",
			emoji.Flag,
			len(runners),
			r.MaxRunners,
		),
		Description: fmt.Sprintf("%s\n\n-# %s", list, status),
		Color:       discord.EmbedColor,
		Footer: &discordgo.MessageEmbedFooter{
			Text:    fmt.Sprintf("Iniciada por %s. Distância: %d", r.HostName, r.Goal),
			IconURL: r.HostAvatarURL,
		},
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

func trackResponse(ranking []runner) bangboo.Response {
	var track strings.Builder

	for _, runner := range ranking {
		line := fmt.Sprintf(
			"%s %s%s\n",
			runner.Distance(),
			strings.Repeat(".", runner.Progress),
			runner.Animal,
		)

		if utf8.RuneCountInString(track.String())+utf8.RuneCountInString(line) > maxMessageLength {
			break
		}

		track.WriteString(line)
	}

	return bangboo.Response{Content: track.String()}
}

func resultEmbed(ranking []runner) *discordgo.MessageEmbed {
	medals := []string{"🥇", "🥈", "🥉"}
	top := ranking[:min(len(ranking), podiumSize)]

	lines := make([]string, 0, len(top))
	for i, runner := range top {
		lines = append(lines, fmt.Sprintf(
			"%s %s <@%s> - %s",
			medals[i],
			runner.Animal,
			runner.UserID,
			runner.Distance(),
		))
	}

	return &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("%s Resultado da corrida", emoji.Podium),
		Description: strings.Join(lines, "\n"),
		Color:       discord.EmbedColor,
	}
}

func busyResponse() bangboo.Response {
	content := fmt.Sprintf(
		"%s Já existe uma corrida neste canal, espere ela acabar para começar outra.",
		emoji.Alert,
	)

	return bangboo.Response{Content: content, Ephemeral: true}
}
