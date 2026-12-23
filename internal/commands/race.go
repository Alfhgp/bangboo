package commands

import (
	"fmt"
	"slices"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/games/race"
)

const animalsPerRow = 5

func raceCommand() Command {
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

			r := race.New(i.Member.User.ID, maxRunners, goal)

			return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseChannelMessageWithSource,
				Data: &discordgo.InteractionResponseData{
					Embeds:     []*discordgo.MessageEmbed{raceLobbyEmbed(r, i.Member)},
					Components: raceLobbyComponents(r),
				},
			})
		},
	}
}

func raceLobbyEmbed(r *race.Race, host *discordgo.Member) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("Corredores - 0/%d", r.MaxRunners),
		Description: "Ninguém escolheu um animal ainda.",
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
