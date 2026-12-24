package commands

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/games/race"
)

const animalsPerRow = 5

func raceCommand(races *race.Tracker) Command {
	minRunners := float64(race.MinRunners)
	minDistance := float64(1)

	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "corrida",
			Description: "Corra com animais e boa sorte!",
			Contexts:    &[]discordgo.InteractionContextType{discordgo.InteractionContextGuild},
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
		},
		Run: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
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
				ChannelID:  i.ChannelID,
				HostID:     i.Member.User.ID,
				MaxRunners: maxRunners,
				Goal:       goal,
			})

			if err := races.Add(r); err != nil {
				return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
					Type: discordgo.InteractionResponseChannelMessageWithSource,
					Data: &discordgo.InteractionResponseData{
						Flags:   discordgo.MessageFlagsEphemeral,
						Content: "Já existe uma corrida neste canal, espere ela acabar para começar outra.",
					},
				})
			}
			defer races.Remove(r.ChannelID)

			err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseChannelMessageWithSource,
				Data: &discordgo.InteractionResponseData{
					Embeds:     []*discordgo.MessageEmbed{raceLobbyEmbed(r, nil, raceLobbyFooter(i.Member, r.Goal))},
					Components: raceLobbyComponents(r, nil),
				},
			})
			if err != nil {
				return err
			}

			time.Sleep(time.Until(r.StartsAt))

			if err := s.InteractionResponseDelete(i.Interaction); err != nil {
				return fmt.Errorf("delete lobby: %w", err)
			}

			_, err = s.ChannelMessageSend(i.ChannelID, "Quantidade de corredores insuficiente. Corrida cancelada.")

			return err
		},
		Component: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			r, ok := races.Find(i.ChannelID)

			_, id, _ := strings.Cut(i.MessageComponentData().CustomID, ":")
			action, arg, _ := strings.Cut(id, ":")

			if !ok || action != "join" {
				return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
					Type: discordgo.InteractionResponseDeferredMessageUpdate,
				})
			}

			position, err := strconv.Atoi(arg)
			if err != nil {
				return fmt.Errorf("parse animal position %q: %w", arg, err)
			}

			err = r.Join(i.Member.User.ID, i.Member.User.Username, position)
			if err != nil && !errors.Is(err, race.ErrAnimalTaken) && !errors.Is(err, race.ErrFull) {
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
	}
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

	return &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("Corredores: %d/%d", len(runners), r.MaxRunners),
		Description: fmt.Sprintf("%s\n\n-# Começa <t:%d:R>.", list, r.StartsAt.Unix()),
		Color:       0xFF6B00,
		Footer:      footer,
	}
}

func raceLobbyFooter(host *discordgo.Member, goal int) *discordgo.MessageEmbedFooter {
	return &discordgo.MessageEmbedFooter{
		Text:    fmt.Sprintf("Iniciada por %s. Distância: %d", host.DisplayName(), goal),
		IconURL: host.User.AvatarURL(""),
	}
}

func raceLobbyComponents(r *race.Race, runners []race.Runner) []discordgo.MessageComponent {
	taken := make(map[string]bool, len(runners))
	for _, runner := range runners {
		taken[runner.Animal] = true
	}

	full := len(runners) >= r.MaxRunners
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
				Disabled: taken[animal] || full,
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
			},
			discordgo.Button{
				CustomID: "corrida:cancel",
				Label:    "Cancelar",
				Style:    discordgo.DangerButton,
			},
		},
	})

	return rows
}
