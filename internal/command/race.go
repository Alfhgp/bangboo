package command

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/database"
	"github.com/alfhgp/bangboo/internal/discord"
	"github.com/alfhgp/bangboo/internal/discord/emoji"
	"github.com/alfhgp/bangboo/internal/discord/reply"
	"github.com/alfhgp/bangboo/internal/games"
	"github.com/alfhgp/bangboo/internal/games/race"
	"github.com/alfhgp/bangboo/internal/podium"
)

const (
	animalsPerRow        = 5
	maxMessageLength     = 2000
	messagesBeforeResend = 7
	racePermissions      = discordgo.PermissionViewChannel | discordgo.PermissionSendMessages | discordgo.PermissionEmbedLinks | discordgo.PermissionAttachFiles
	podiumTimeout        = 15 * time.Second
)

func registerRace(router *Router, db *sql.DB) {
	races := games.NewTracker[*race.Race]()

	minRunners := float64(race.MinRunners)
	minDistance := float64(1)

	router.AddCommand(Command{
		Name:        "corrida",
		Description: "Corra com animais e boa sorte!",
		Options: []*discordgo.ApplicationCommandOption{
			{
				Name:        "jogadores",
				Description: fmt.Sprintf("Limite de jogadores nesta partida (%d~%d)", race.MinRunners, race.MaxRunners),
				Type:        discordgo.ApplicationCommandOptionInteger,
				MinValue:    &minRunners,
				MaxValue:    race.MaxRunners,
			},
			{
				Name:        "distância",
				Description: fmt.Sprintf("Distância a ser percorrida (1~%d)", race.MaxDistance),
				Type:        discordgo.ApplicationCommandOptionInteger,
				MinValue:    &minDistance,
				MaxValue:    race.MaxDistance,
			},
		},
		Run: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			if i.AppPermissions&racePermissions != racePermissions {
				return reply.Private(s, i, fmt.Sprintf("%s Preciso das permissões de ver o canal, enviar mensagens, inserir links e anexar arquivos aqui para começar uma corrida.", emoji.Perm))
			}

			maxRunners, goal := race.MaxRunners, race.MaxDistance

			for _, opt := range i.ApplicationCommandData().Options {
				switch opt.Name {
				case "jogadores":
					maxRunners = int(opt.IntValue())
				case "distância":
					goal = int(opt.IntValue())
				}
			}

			r := race.New(race.Options{
				ID:         i.ID,
				ChannelID:  i.ChannelID,
				HostID:     i.Member.User.ID,
				MaxRunners: maxRunners,
				Goal:       goal,
			})

			if err := races.Add(r.ChannelID, r); err != nil {
				return reply.Private(s, i, fmt.Sprintf("%s Já existe uma corrida neste canal, espere ela acabar para começar outra.", emoji.Alert))
			}
			defer races.Remove(r.ChannelID)

			footer := raceLobbyFooter(i.Member, r.Goal)

			err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseChannelMessageWithSource,
				Data: &discordgo.InteractionResponseData{
					Embeds:     []*discordgo.MessageEmbed{raceLobbyEmbed(r, nil, footer)},
					Components: raceLobbyComponents(r, nil),
				},
			})
			if err != nil {
				return err
			}

			outcome := r.Wait()
			runners := r.Runners()

			if outcome == race.Cancelled || len(runners) < race.MinRunners {
				if err := s.InteractionResponseDelete(i.Interaction); err != nil && !discord.IsUnknownMessage(err) {
					return fmt.Errorf("delete lobby: %w", err)
				}

				if outcome == race.Cancelled {
					return nil
				}

				_, err = s.ChannelMessageSend(i.ChannelID, fmt.Sprintf("%s Quantidade de corredores insuficiente. Corrida cancelada.", emoji.Info))
				return err
			}

			components := raceLobbyComponents(r, runners)

			_, err = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
				Embeds:     &[]*discordgo.MessageEmbed{raceLobbyEmbed(r, runners, footer)},
				Components: &components,
			})
			if err != nil && !discord.IsUnknownMessage(err) {
				return fmt.Errorf("lock lobby: %w", err)
			}

			r.ResetMessages()

			track, err := s.ChannelMessageSend(i.ChannelID, raceTrackContent(r.Ranking()))
			if err != nil {
				return fmt.Errorf("send track: %w", err)
			}

			for !r.Finished() {
				time.Sleep(race.TickInterval)
				r.Advance()

				content := raceTrackContent(r.Ranking())

				if r.Messages() < messagesBeforeResend {
					_, err := s.ChannelMessageEdit(i.ChannelID, track.ID, content)
					if err == nil {
						continue
					}

					if !discord.IsUnknownMessage(err) {
						return fmt.Errorf("update track: %w", err)
					}
				} else {
					r.ResetMessages()

					if err := s.ChannelMessageDelete(i.ChannelID, track.ID); err != nil && !discord.IsUnknownMessage(err) {
						return fmt.Errorf("delete track: %w", err)
					}
				}

				track, err = s.ChannelMessageSend(i.ChannelID, content)
				if err != nil {
					return fmt.Errorf("resend track: %w", err)
				}
			}

			if err := s.ChannelMessageDelete(i.ChannelID, track.ID); err != nil && !discord.IsUnknownMessage(err) {
				return fmt.Errorf("delete track: %w", err)
			}

			if err := s.InteractionResponseDelete(i.Interaction); err != nil && !discord.IsUnknownMessage(err) {
				return fmt.Errorf("delete lobby: %w", err)
			}

			ranking := r.Ranking()

			if err := saveRace(context.Background(), db, r, ranking); err != nil {
				return err
			}

			ctx, cancel := context.WithTimeout(context.Background(), podiumTimeout)
			defer cancel()

			podiumImage, err := racePodium(ctx, s, i.GuildID, ranking)
			if err != nil {
				return err
			}

			_, err = s.ChannelMessageSendComplex(i.ChannelID, &discordgo.MessageSend{
				Embeds: []*discordgo.MessageEmbed{
					{
						Image: &discordgo.MessageEmbedImage{URL: "attachment://podium.png"},
						Color: 0xFF6B00,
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
				return fmt.Errorf("send result: %w", err)
			}

			return nil
		},
	})

	router.AddComponent(Component{
		ID: "corrida:join",
		Run: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			r, ok := findRaceLobby(races, i)
			if !ok {
				return reply.Ack(s, i)
			}

			arg := strings.TrimPrefix(i.MessageComponentData().CustomID, "corrida:join:")

			position, err := strconv.Atoi(arg)
			if err != nil {
				return fmt.Errorf("parse animal position %q: %w", arg, err)
			}

			err = r.Join(i.Member.User.ID, i.Member.User.Username, position)
			if err != nil && !errors.Is(err, race.ErrAnimalTaken) && !errors.Is(err, race.ErrLocked) {
				return err
			}

			var footer *discordgo.MessageEmbedFooter
			if len(i.Message.Embeds) > 0 {
				footer = i.Message.Embeds[0].Footer
			}

			runners := r.Runners()

			return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseUpdateMessage,
				Data: &discordgo.InteractionResponseData{
					Embeds:     []*discordgo.MessageEmbed{raceLobbyEmbed(r, runners, footer)},
					Components: raceLobbyComponents(r, runners),
				},
			})
		},
	})

	router.AddComponent(Component{
		ID: "corrida:start",
		Run: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			if r, ok := findRaceLobby(races, i); ok {
				_ = r.Start(i.Member.User.ID)
			}

			return reply.Ack(s, i)
		},
	})

	router.AddComponent(Component{
		ID: "corrida:cancel",
		Run: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			if r, ok := findRaceLobby(races, i); ok {
				_ = r.Cancel(i.Member.User.ID)
			}

			return reply.Ack(s, i)
		},
	})

	router.AddListener(func(s *discordgo.Session, m *discordgo.MessageCreate) {
		if m.Author.ID == s.State.User.ID {
			return
		}

		if r, ok := races.Find(m.ChannelID); ok {
			r.CountMessage()
		}
	})
}

func findRaceLobby(races *games.Tracker[*race.Race], i *discordgo.InteractionCreate) (*race.Race, bool) {
	r, ok := races.Find(i.ChannelID)

	lobby := i.Message.InteractionMetadata

	if !ok || lobby == nil || lobby.ID != r.ID {
		return nil, false
	}

	return r, true
}

func raceLobbyEmbed(r *race.Race, runners []race.Runner, footer *discordgo.MessageEmbedFooter) *discordgo.MessageEmbed {
	list := "Ninguém escolheu um animal ainda."

	if len(runners) > 0 {
		lines := make([]string, 0, len(runners))
		for _, runner := range runners {
			lines = append(lines, fmt.Sprintf("%s <@%s>", runner.Animal, runner.UserID))
		}

		list = strings.Join(lines, "\n")
	}

	status := fmt.Sprintf("Começa <t:%d:R>.", r.StartsAt.Unix())
	if r.Locked() {
		status = "A corrida começou!"
	}

	return &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("%s Corredores: %d/%d", emoji.Flag, len(runners), r.MaxRunners),
		Description: fmt.Sprintf("%s\n\n-# %s", list, status),
		Color:       0xFF6B00,
		Footer:      footer,
	}
}

func raceTrackContent(ranking []race.Runner) string {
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

func racePodium(ctx context.Context, s *discordgo.Session, guildID string, ranking []race.Runner) ([]byte, error) {
	top := ranking[:min(len(ranking), race.PodiumSize)]
	places := make([]podium.Place, 0, len(top))

	for _, runner := range top {
		member, err := s.GuildMember(guildID, runner.UserID, discordgo.WithContext(ctx))
		if err != nil {
			return nil, fmt.Errorf("fetch podium member: %w", err)
		}

		avatar, err := discord.FetchAvatar(ctx, s, member, "256")
		if err != nil {
			return nil, err
		}

		places = append(places, podium.Place{
			Name:   member.DisplayName(),
			Score:  fmt.Sprintf("%.2f", float64(runner.Progress)/10),
			Avatar: avatar,
		})
	}

	return podium.Render(places)
}

func saveRace(ctx context.Context, db *sql.DB, r *race.Race, ranking []race.Runner) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("save race: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	queries := database.New(tx)

	gameID, err := queries.CreateGame(ctx, database.CreateGameParams{
		Name:      "race",
		ChannelID: r.ChannelID,
		HostID:    r.HostID,
	})
	if err != nil {
		return fmt.Errorf("save race: %w", err)
	}

	for i, runner := range ranking {
		var wins, podiums int64

		if i == 0 {
			wins = 1
		}

		if i < race.PodiumSize {
			podiums = 1
		}

		err := queries.RecordRaceResult(ctx, database.RecordRaceResultParams{
			ID:      runner.UserID,
			Wins:    wins,
			Podiums: podiums,
		})
		if err != nil {
			return fmt.Errorf("save race: %w", err)
		}

		err = queries.AddGamePlayer(ctx, database.AddGamePlayerParams{
			GameID:   gameID,
			MemberID: runner.UserID,
			Position: int64(i + 1),
		})
		if err != nil {
			return fmt.Errorf("save race: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("save race: %w", err)
	}

	return nil
}

func raceLobbyFooter(host *discordgo.Member, goal int) *discordgo.MessageEmbedFooter {
	return &discordgo.MessageEmbedFooter{
		Text:    fmt.Sprintf("Iniciada por %s. Distância: %d", host.DisplayName(), goal),
		IconURL: host.User.AvatarURL(""),
	}
}

func raceLobbyComponents(r *race.Race, runners []race.Runner) []discordgo.MessageComponent {
	if r.Locked() {
		return []discordgo.MessageComponent{}
	}

	taken := make(map[string]bool, len(runners))
	for _, runner := range runners {
		taken[runner.Animal] = true
	}

	hasEnoughRunners := len(runners) >= race.MinRunners

	startLabel := "Iniciar"
	if !hasEnoughRunners {
		startLabel = fmt.Sprintf("Iniciar %d/%d", len(runners), race.MinRunners)
	}

	rows := make([]discordgo.MessageComponent, 0, len(r.Animals)/animalsPerRow+1)

	for row := range slices.Chunk(r.Animals, animalsPerRow) {
		buttons := make([]discordgo.MessageComponent, 0, len(row))

		for _, animal := range row {
			position := len(rows)*animalsPerRow + len(buttons)

			// fmt.Printf("corrida:join:%d\n", position)

			buttons = append(buttons, discordgo.Button{
				CustomID: fmt.Sprintf("corrida:join:%d", position),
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
				CustomID: "corrida:start",
				Label:    startLabel,
				Style:    discordgo.SuccessButton,
				Disabled: !hasEnoughRunners,
				Emoji:    emoji.Check.Component(),
			},
			discordgo.Button{
				CustomID: "corrida:cancel",
				Label:    "Cancelar",
				Style:    discordgo.DangerButton,
				Emoji:    emoji.Cross.Component(),
			},
		},
	})

	return rows
}
