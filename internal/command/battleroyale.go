package command

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/database"
	"github.com/alfhgp/bangboo/internal/discord"
	"github.com/alfhgp/bangboo/internal/discord/emoji"
	"github.com/alfhgp/bangboo/internal/discord/reply"
	"github.com/alfhgp/bangboo/internal/games"
	"github.com/alfhgp/bangboo/internal/games/battle"
)

const battlePermissions = discordgo.PermissionViewChannel | discordgo.PermissionSendMessages | discordgo.PermissionEmbedLinks

func registerBattleRoyale(router *Router, db *sql.DB) {
	battles := games.NewTracker[*battle.Battle]()

	router.AddCommand(Command{
		Name:        "battleroyale",
		Description: "Entre na Arena e lute por sua vida!",
		Run: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			if i.AppPermissions&battlePermissions != battlePermissions {
				return reply.Private(s, i, fmt.Sprintf("%s Preciso das permissões de ver o canal, enviar mensagens e inserir links aqui para começar um Battle Royale.", emoji.Perm))
			}

			guild, err := s.State.Guild(i.GuildID)
			if err != nil {
				return fmt.Errorf("find guild: %w", err)
			}

			b := battle.New(battle.Options{
				ID:        i.ID,
				ChannelID: i.ChannelID,
				HostID:    i.Member.User.ID,
				BotName:   s.State.User.Username,
				GuildName: guild.Name,
			})

			if err := battles.Add(b.ChannelID, b); err != nil {
				return reply.Private(s, i, fmt.Sprintf("%s Já existe um Battle Royale neste canal, espere ele acabar para começar outro.", emoji.Alert))
			}
			defer battles.Remove(b.ChannelID)

			footer := battleLobbyFooter(i.Member)

			err = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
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

			b.ResetMessages()

			arena, err := s.ChannelMessageSendEmbed(i.ChannelID, battleArenaEmbed(b))
			if err != nil {
				return fmt.Errorf("send arena: %w", err)
			}

			delay := battle.StartDelay

			for !b.Finished() {
				time.Sleep(delay)
				delay = battle.RoundInterval

				b.Round()

				embed := battleArenaEmbed(b)

				if b.Messages() < messagesBeforeResend {
					_, err := s.ChannelMessageEditEmbed(i.ChannelID, arena.ID, embed)
					if err == nil {
						continue
					}

					if !discord.IsUnknownMessage(err) {
						return fmt.Errorf("update arena: %w", err)
					}
				} else {
					b.ResetMessages()

					if err := s.ChannelMessageDelete(i.ChannelID, arena.ID); err != nil && !discord.IsUnknownMessage(err) {
						return fmt.Errorf("delete arena: %w", err)
					}
				}

				arena, err = s.ChannelMessageSendEmbed(i.ChannelID, embed)
				if err != nil {
					return fmt.Errorf("resend arena: %w", err)
				}
			}

			if err := s.ChannelMessageDelete(i.ChannelID, arena.ID); err != nil && !discord.IsUnknownMessage(err) {
				return fmt.Errorf("delete arena: %w", err)
			}

			time.Sleep(battle.ResultDelay)

			if err := s.InteractionResponseDelete(i.Interaction); err != nil && !discord.IsUnknownMessage(err) {
				return fmt.Errorf("delete lobby: %w", err)
			}

			if err := saveBattle(context.Background(), db, b); err != nil {
				return err
			}

			_, err = s.ChannelMessageSendEmbed(i.ChannelID, battleResultEmbed(b))
			if err != nil {
				return fmt.Errorf("send result: %w", err)
			}

			return nil
		},
	})

	router.AddComponent(Component{
		ID: "battleroyale:join",
		Run: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			b, ok := findBattleLobby(battles, i)
			if !ok {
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
	})

	router.AddComponent(Component{
		ID: "battleroyale:start",
		Run: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			if b, ok := findBattleLobby(battles, i); ok {
				_ = b.Start(i.Member.User.ID)
			}

			return reply.Ack(s, i)
		},
	})

	router.AddComponent(Component{
		ID: "battleroyale:cancel",
		Run: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			if b, ok := findBattleLobby(battles, i); ok {
				_ = b.Cancel(i.Member.User.ID)
			}

			return reply.Ack(s, i)
		},
	})

	router.AddListener(func(s *discordgo.Session, m *discordgo.MessageCreate) {
		if m.Author.ID == s.State.User.ID {
			return
		}

		if b, ok := battles.Find(m.ChannelID); ok {
			b.CountMessage()
		}
	})
}

func findBattleLobby(battles *games.Tracker[*battle.Battle], i *discordgo.InteractionCreate) (*battle.Battle, bool) {
	b, ok := battles.Find(i.ChannelID)

	lobby := i.Message.InteractionMetadata

	if !ok || lobby == nil || lobby.ID != b.ID {
		return nil, false
	}

	return b, true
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

	status := fmt.Sprintf("Começa <t:%d:R>.", b.StartsAt().Unix())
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

func saveBattle(ctx context.Context, db *sql.DB, b *battle.Battle) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("save battle: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	queries := database.New(tx)

	gameID, err := queries.CreateGame(ctx, database.CreateGameParams{
		Name:      "battleroyale",
		ChannelID: b.ChannelID,
		HostID:    b.HostID,
	})
	if err != nil {
		return fmt.Errorf("save battle: %w", err)
	}

	for i, player := range b.Scoreboard() {
		var wins, deaths int64

		if player.Alive {
			wins = 1
		} else {
			deaths = 1
		}

		err := queries.RecordBattleResult(ctx, database.RecordBattleResultParams{
			ID:     player.UserID,
			Wins:   wins,
			Kills:  int64(player.Kills),
			Deaths: deaths,
		})
		if err != nil {
			return fmt.Errorf("save battle: %w", err)
		}

		err = queries.AddGamePlayer(ctx, database.AddGamePlayerParams{
			GameID:   gameID,
			MemberID: player.UserID,
			Position: int64(i + 1),
		})
		if err != nil {
			return fmt.Errorf("save battle: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("save battle: %w", err)
	}

	return nil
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

func battleArenaEmbed(b *battle.Battle) *discordgo.MessageEmbed {
	log := fmt.Sprintf("%s Os jogadores estão entrando na arena...", emoji.Swords)
	if lines := b.Log(); len(lines) > 0 {
		log = strings.Join(lines, "\n")
	}

	alive, dead := 0, 0
	for _, player := range b.Players() {
		if player.Alive {
			alive++
		} else {
			dead++
		}
	}

	aliveLabel := "vivos"
	if alive == 1 {
		aliveLabel = "vivo"
	}

	deadLabel := "mortos"
	if dead == 1 {
		deadLabel = "morto"
	}

	return &discordgo.MessageEmbed{
		Description: fmt.Sprintf("%s\n\n-# %d %s - %d %s", log, alive, aliveLabel, dead, deadLabel),
		Color:       0xFF6B00,
	}
}

func battleResultEmbed(b *battle.Battle) *discordgo.MessageEmbed {
	scoreboard := b.Scoreboard()

	lines := make([]string, 0, len(scoreboard))
	for _, player := range scoreboard {
		killsLabel := "abates"
		if player.Kills == 1 {
			killsLabel = "abate"
		}

		icon := emoji.Elim
		if player.Alive {
			icon = emoji.Crown
		}

		lines = append(lines, fmt.Sprintf("%s <@%s> - %d %s", icon, player.UserID, player.Kills, killsLabel))
	}

	title := fmt.Sprintf("## %s <@%s> venceu o Battle Royale!", emoji.Crown, scoreboard[0].UserID)
	summary := fmt.Sprintf("### Placar\n%s\n\n-# %d jogadores participaram desta partida.", strings.Join(lines, "\n"), len(scoreboard))

	log := b.Log()
	description := fmt.Sprintf("%s\n%s\n\n%s", title, strings.Join(log, "\n"), summary)

	for utf8.RuneCountInString(description) > 4096 {
		log = log[1:]
		description = fmt.Sprintf("%s\n%s\n\n%s", title, strings.Join(log, "\n"), summary)
	}

	return &discordgo.MessageEmbed{
		Description: description,
		Color:       0xFF6B00,
	}
}
