package commands

import (
	"fmt"
	"slices"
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
					Embeds:     []*discordgo.MessageEmbed{raceLobbyEmbed(r, i.Member)},
					Components: raceLobbyComponents(r),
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
	}
}

func raceLobbyEmbed(r *race.Race, host *discordgo.Member) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("Corredores - 0/%d", r.MaxRunners),
		Description: fmt.Sprintf("Ninguém escolheu um animal ainda.\n\n-# Começa <t:%d:R>.", r.StartsAt.Unix()),
		Color:       0xFF6B00,
		Footer: &discordgo.MessageEmbedFooter{
			Text:    fmt.Sprintf("Iniciada por %s. Distância: %d", host.DisplayName(), r.Goal),
			IconURL: host.User.AvatarURL(""),
		},
	}
}

func raceLobbyComponents(r *race.Race) []discordgo.MessageComponent {
	rows := make([]discordgo.MessageComponent, 0, len(r.Animals)/animalsPerRow+1)

	for row := range slices.Chunk(r.Animals, animalsPerRow) {
		buttons := make([]discordgo.MessageComponent, 0, len(row))

		for _, animal := range row {
			position := len(rows)*animalsPerRow + len(buttons)

			buttons = append(buttons, discordgo.Button{
				CustomID: fmt.Sprintf("race:join:%d", position),
				Emoji:    &discordgo.ComponentEmoji{Name: animal},
				Style:    discordgo.SecondaryButton,
			})
		}

		rows = append(rows, discordgo.ActionsRow{Components: buttons})
	}

	rows = append(rows, discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.Button{
				CustomID: "race:start",
				Label:    fmt.Sprintf("Iniciar 0/%d", race.MinRunners),
				Style:    discordgo.SuccessButton,
				Disabled: true,
			},
			discordgo.Button{
				CustomID: "race:cancel",
				Label:    "Cancelar",
				Style:    discordgo.DangerButton,
			},
		},
	})

	return rows
}
