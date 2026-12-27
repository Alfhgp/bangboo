package ranking

import (
	"context"
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/alfhgp/bangboo/internal/bangboo"
	"github.com/alfhgp/bangboo/internal/database"
	"github.com/alfhgp/bangboo/internal/discord"
	"github.com/alfhgp/bangboo/internal/discord/emoji"
)

const pageSize = 10

var Plugin = &bangboo.Plugin{
	Name:     "ranking",
	Commands: []*bangboo.Command{rankingCommand},
}

var games = map[string]struct {
	name string
	stat database.Stat
}{
	"race":         {name: "Corrida", stat: database.StatRaceWins},
	"battleroyale": {name: "Battle Royale", stat: database.StatBattleWins},
}

var rankingCommand = &bangboo.Command{
	Name:        "ranking",
	Description: "Veja quem lidera nos meus jogos.",
	Options: []*discordgo.ApplicationCommandOption{
		{
			Name:        "jogo",
			Description: "Jogo do ranking",
			Type:        discordgo.ApplicationCommandOptionString,
			Required:    true,
			Choices: []*discordgo.ApplicationCommandOptionChoice{
				{Name: "Corrida", Value: "race"},
				{Name: "Battle Royale", Value: "battleroyale"},
			},
		},
	},
	BotPermissions: discordgo.PermissionViewChannel | discordgo.PermissionSendMessages | discordgo.PermissionEmbedLinks,
	Run: func(c *bangboo.Context) error {
		game, ok := games[c.String("jogo", "")]
		if !ok {
			return fmt.Errorf("unknown game %q", c.String("jogo", ""))
		}

		entries, err := database.TopMembers(context.Background(), c.DB, game.stat, pageSize)
		if err != nil {
			return fmt.Errorf("load ranking: %w", err)
		}

		return c.Reply(bangboo.Response{
			Embeds: []*discordgo.MessageEmbed{rankingEmbed(game.name, entries)},
		})
	},
}

func rankingEmbed(game string, entries []database.RankingEntry) *discordgo.MessageEmbed {
	list := "Ninguém venceu ainda."

	if len(entries) > 0 {
		lines := make([]string, 0, len(entries))

		for i, entry := range entries {
			label := "vitórias"
			if entry.Value == 1 {
				label = "vitória"
			}

			lines = append(lines, fmt.Sprintf("**#%d** <@%s> - %d %s", i+1, entry.MemberID, entry.Value, label))
		}

		list = strings.Join(lines, "\n")
	}

	return &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("%s Ranking: %s - Vitórias", emoji.Podium, game),
		Description: list,
		Color:       discord.EmbedColor,
	}
}
