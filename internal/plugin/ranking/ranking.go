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
	Name:       "ranking",
	Commands:   []*bangboo.Command{rankingCommand},
	Components: []*bangboo.Component{statSelect},
}

type stat struct {
	id       database.Stat
	icon     emoji.Emoji
	label    string
	singular string
	plural   string
}

type game struct {
	name  string
	stats []stat
}

var games = map[string]game{
	"race": {
		name: "Corrida",
		stats: []stat{
			{
				id:       database.StatRaceWins,
				icon:     emoji.Win,
				label:    "Vitórias",
				singular: "vitória",
				plural:   "vitórias",
			},
			{
				id:       database.StatRacePodiums,
				icon:     emoji.Podium,
				label:    "Pódios",
				singular: "pódio",
				plural:   "pódios",
			},
			{
				id:       database.StatRaceMatches,
				icon:     emoji.Flag,
				label:    "Partidas",
				singular: "partida",
				plural:   "partidas",
			},
		},
	},
	"battleroyale": {
		name: "Battle Royale",
		stats: []stat{
			{
				id:       database.StatBattleWins,
				icon:     emoji.Win,
				label:    "Vitórias",
				singular: "vitória",
				plural:   "vitórias",
			},
			{
				id:       database.StatBattleKills,
				icon:     emoji.Sword,
				label:    "Abates",
				singular: "abate",
				plural:   "abates",
			},
			{
				id:       database.StatBattleDeaths,
				icon:     emoji.Elim,
				label:    "Mortes",
				singular: "morte",
				plural:   "mortes",
			},
			{
				id:       database.StatBattleMatches,
				icon:     emoji.Swords,
				label:    "Partidas",
				singular: "partida",
				plural:   "partidas",
			},
		},
	},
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
		g, ok := games[c.String("jogo", "")]
		if !ok {
			return fmt.Errorf("unknown game %q", c.String("jogo", ""))
		}

		response, err := rankingResponse(c, g, g.stats[0])
		if err != nil {
			return err
		}

		return c.Reply(response)
	},
}

var statSelect = &bangboo.Component{
	ID: "/ranking/stat",
	Run: func(c *bangboo.Context) error {
		command := c.Message.InteractionMetadata

		isAuthor := command != nil && command.User.ID == c.Member.User.ID
		if !isAuthor {
			return c.Ack()
		}

		g, s, ok := findStat(database.Stat(c.Values()[0]))
		if !ok {
			return fmt.Errorf("unknown stat %q", c.Values()[0])
		}

		response, err := rankingResponse(c, g, s)
		if err != nil {
			return err
		}

		return c.Update(response)
	},
}

func findStat(id database.Stat) (game, stat, bool) {
	for _, g := range games {
		for _, s := range g.stats {
			if s.id == id {
				return g, s, true
			}
		}
	}

	return game{}, stat{}, false
}

func rankingResponse(c *bangboo.Context, g game, s stat) (bangboo.Response, error) {
	entries, err := database.TopMembers(context.Background(), c.DB, s.id, pageSize)
	if err != nil {
		return bangboo.Response{}, fmt.Errorf("load ranking: %w", err)
	}

	return bangboo.Response{
		Embeds:     []*discordgo.MessageEmbed{rankingEmbed(g, s, entries)},
		Components: rankingComponents(g, s),
	}, nil
}

func rankingEmbed(g game, s stat, entries []database.RankingEntry) *discordgo.MessageEmbed {
	list := "Ninguém aparece neste ranking ainda."

	if len(entries) > 0 {
		lines := make([]string, 0, len(entries))

		for i, entry := range entries {
			label := s.plural
			if entry.Value == 1 {
				label = s.singular
			}

			lines = append(lines, fmt.Sprintf("**#%d** <@%s> - %d %s", i+1, entry.MemberID, entry.Value, label))
		}

		list = strings.Join(lines, "\n")
	}

	return &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("%s Ranking: %s - %s", emoji.Podium, g.name, s.label),
		Description: list,
		Color:       discord.EmbedColor,
	}
}

func rankingComponents(g game, current stat) []discordgo.MessageComponent {
	options := make([]discordgo.SelectMenuOption, 0, len(g.stats))
	for _, s := range g.stats {
		options = append(options, discordgo.SelectMenuOption{
			Label:   s.label,
			Value:   string(s.id),
			Emoji:   s.icon.Component(),
			Default: s.id == current.id,
		})
	}

	return []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType: discordgo.StringSelectMenu,
					CustomID: "/ranking/stat",
					Options:  options,
				},
			},
		},
	}
}
