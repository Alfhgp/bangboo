package commands

import (
	"fmt"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/discord"
	"github.com/alfhgp/bangboo/internal/discord/emoji"
	"github.com/alfhgp/bangboo/internal/discord/reply"
	"github.com/alfhgp/bangboo/internal/games"
	"github.com/alfhgp/bangboo/internal/games/battle"
)

const battlePermissions = discordgo.PermissionViewChannel | discordgo.PermissionSendMessages

func battleRoyaleCommand(battles *games.Tracker[*battle.Battle]) Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "battleroyale",
			Description: "Entre na Arena e lute por sua vida!",
			Contexts:    &[]discordgo.InteractionContextType{discordgo.InteractionContextGuild},
		},
		Run: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			if i.AppPermissions&battlePermissions != battlePermissions {
				return reply.Private(s, i, fmt.Sprintf("%s Preciso das permissões de ver o canal e enviar mensagens aqui para começar um Battle Royale.", emoji.Perm))
			}

			b := battle.New(battle.Options{
				ChannelID: i.ChannelID,
				HostID:    i.Member.User.ID,
			})

			if err := battles.Add(b.ChannelID, b); err != nil {
				return reply.Private(s, i, fmt.Sprintf("%s Já existe um Battle Royale neste canal, espere ele acabar para começar outro.", emoji.Alert))
			}
			defer battles.Remove(b.ChannelID)

			err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseChannelMessageWithSource,
				Data: &discordgo.InteractionResponseData{
					Embeds:     []*discordgo.MessageEmbed{battleLobbyEmbed(b, battleLobbyFooter(i.Member))},
					Components: battleLobbyComponents(),
				},
			})
			if err != nil {
				return err
			}

			time.Sleep(time.Until(b.StartsAt))

			if err := s.InteractionResponseDelete(i.Interaction); err != nil && !discord.IsUnknownMessage(err) {
				return fmt.Errorf("delete lobby: %w", err)
			}

			_, err = s.ChannelMessageSend(i.ChannelID, fmt.Sprintf("%s Quantidade de jogadores insuficiente. Battle Royale cancelado.", emoji.Info))

			return err
		},
	}
}

func battleLobbyEmbed(b *battle.Battle, footer *discordgo.MessageEmbedFooter) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("%s Jogadores: 0/%d", emoji.Swords, battle.MaxPlayers),
		Description: fmt.Sprintf("Ninguém entrou ainda.\n\n-# Começa <t:%d:R>r.", b.StartsAt.Unix()),
		Color:       0xFF6B00,
		Footer:      footer,
	}
}

func battleLobbyFooter(host *discordgo.Member) *discordgo.MessageEmbedFooter {
	return &discordgo.MessageEmbedFooter{
		Text:    fmt.Sprintf("Iniciada por %s.", host.DisplayName()),
		IconURL: host.User.AvatarURL(""),
	}
}

func battleLobbyComponents() []discordgo.MessageComponent {
	return []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{
					CustomID: "battleroyale:join",
					Label:    "Entrar / Sair",
					Style:    discordgo.SecondaryButton,
					Emoji:    emoji.Sword.Component(),
				},
				discordgo.Button{
					CustomID: "battleroyale:start",
					Label:    fmt.Sprintf("Iniciar 0/%d", battle.MinPlayers),
					Style:    discordgo.SuccessButton,
					Disabled: true,
					Emoji:    emoji.Check.Component(),
				},
				discordgo.Button{
					CustomID: "battleroyale:cancel",
					Label:    "Cancelar",
					Style:    discordgo.DangerButton,
					Emoji:    emoji.Cross.Component(),
				},
			},
		},
	}
}
