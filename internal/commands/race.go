package commands

import (
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/games/race"
)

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
					Embeds: []*discordgo.MessageEmbed{raceLobbyEmbed(r)},
				},
			})
		},
	}
}

func raceLobbyEmbed(r *race.Race) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("Corredores - 0/%d", r.MaxRunners),
		Description: "Ninguém escolheu um animal ainda.",
		Color:       0xFF6B00,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Animais", Value: strings.Join(r.Animals, " ")},
			{Name: "Distância", Value: fmt.Sprint(r.Goal), Inline: true},
			{Name: "Criada por", Value: "<@" + r.HostID + ">", Inline: true},
		},
	}
}
