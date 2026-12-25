package commands

import (
	"errors"
	"fmt"
	"strings"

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
				ID:        i.ID,
				ChannelID: i.ChannelID,
				HostID:    i.Member.User.ID,
			})

			if err := battles.Add(b.ChannelID, b); err != nil {
				return reply.Private(s, i, fmt.Sprintf("%s Já existe um Battle Royale neste canal, espere ele acabar para começar outro.", emoji.Alert))
			}
			defer battles.Remove(b.ChannelID)

			footer := battleLobbyFooter(i.Member)

			err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseChannelMessageWithSource,
				Data: &discordgo.InteractionResponseData{
					Embeds:     []*discordgo.MessageEmbed{battleLobbyEmbed(b, nil, footer)},
					Components: battleLobbyComponents(b, nil),
				},
			})
			if err != nil {
				return err
			}

			outcome := b.Wait()
			players := b.Players()

			if outcome == battle.Cancelled || len(players) < battle.MinPlayers {
				if err := s.InteractionResponseDelete(i.Interaction); err != nil && !discord.IsUnknownMessage(err) {
					return fmt.Errorf("delete lobby: %w", err)
				}

				if outcome == battle.Cancelled {
					return nil
				}

				_, err = s.ChannelMessageSend(i.ChannelID, fmt.Sprintf("%s Quantidade de jogadores insuficiente. Battle Royale cancelado.", emoji.Info))
				return err
			}

			components := battleLobbyComponents(b, players)

			_, err = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
				Embeds:     &[]*discordgo.MessageEmbed{battleLobbyEmbed(b, players, footer)},
				Components: &components,
			})
			if err != nil && !discord.IsUnknownMessage(err) {
				return fmt.Errorf("lock lobby: %w", err)
			}

			return nil
		},
		Component: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			b, ok := battles.Find(i.ChannelID)

			_, action, _ := strings.Cut(i.MessageComponentData().CustomID, ":")

			lobby := i.Message.InteractionMetadata

			if !ok || lobby == nil || lobby.ID != b.ID {
				return reply.Ack(s, i)
			}

			switch action {
			case "start":
				_ = b.Start(i.Member.User.ID)
				return reply.Ack(s, i)
			case "cancel":
				_ = b.Cancel(i.Member.User.ID)
				return reply.Ack(s, i)
			}

			err := b.Toggle(i.Member.User.ID, i.Member.User.Username)
			if err != nil && !errors.Is(err, battle.ErrLocked) {
				return err
			}

			var footer *discordgo.MessageEmbedFooter
			if len(i.Message.Embeds) > 0 {
				footer = i.Message.Embeds[0].Footer
			}

			players := b.Players()

			return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseUpdateMessage,
				Data: &discordgo.InteractionResponseData{
					Embeds:     []*discordgo.MessageEmbed{battleLobbyEmbed(b, players, footer)},
					Components: battleLobbyComponents(b, players),
				},
			})
		},
	}
}

func battleLobbyEmbed(b *battle.Battle, players []battle.Player, footer *discordgo.MessageEmbedFooter) *discordgo.MessageEmbed {
	list := "Ninguém entrou ainda."

	if len(players) > 0 {
		mentions := make([]string, 0, len(players))
		for _, player := range players {
			mentions = append(mentions, fmt.Sprintf("<@%s>", player.UserID))
		}

		list = strings.Join(mentions, ", ")
	}

	status := fmt.Sprintf("Começa <t:%d:R>r.", b.StartsAt().Unix())
	if b.Locked() {
		status = "A batalha começou!"
	}

	return &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("%s Jogadores: %d/%d", emoji.Swords, len(players), battle.MaxPlayers),
		Description: fmt.Sprintf("%s\n\n-# %s", list, status),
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

func battleLobbyComponents(b *battle.Battle, players []battle.Player) []discordgo.MessageComponent {
	if b.Locked() {
		return []discordgo.MessageComponent{}
	}

	hasEnoughPlayers := len(players) >= battle.MinPlayers

	startLabel := "Iniciar"
	if !hasEnoughPlayers {
		//fmt.Printf("Iniciar %d/%d\n", len(players), battle.MinPlayers)
		startLabel = fmt.Sprintf("Iniciar %d/%d", len(players), battle.MinPlayers)
	}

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
					Label:    startLabel,
					Style:    discordgo.SuccessButton,
					Disabled: !hasEnoughPlayers,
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
