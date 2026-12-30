package battleroyale

import (
	"context"

	"github.com/alfhgp/bangboo/assets"
	"github.com/alfhgp/bangboo/internal/bangboo"
	"github.com/alfhgp/bangboo/internal/discord"
	"github.com/alfhgp/bangboo/internal/render"
)

func buildPodium(ctx context.Context, c *bangboo.Context, b *battle) ([]byte, error) {
	scoreboard := b.Scoreboard()
	top := scoreboard[:min(len(scoreboard), render.PodiumSize)]
	places := make([]render.PodiumPlace, 0, len(top))

	for _, player := range top {
		profile, err := discord.FetchProfile(
			ctx,
			c.Session,
			c.GuildID,
			player.UserID,
		)
		if err != nil {
			return nil, err
		}

		places = append(places, render.PodiumPlace{
			Name:   profile.Name,
			Score:  killCount(player.Kills),
			Avatar: profile.Avatar,
		})
	}

	return render.Podium(assets.BattleRoyale, places)
}
