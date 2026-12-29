package race

import (
	"context"

	"github.com/alfhgp/bangboo/assets"
	"github.com/alfhgp/bangboo/internal/bangboo"
	"github.com/alfhgp/bangboo/internal/discord"
	"github.com/alfhgp/bangboo/internal/render"
)

func buildPodium(ctx context.Context, c *bangboo.Context, ranking []runner) ([]byte, error) {
	top := ranking[:min(len(ranking), render.PodiumSize)]
	places := make([]render.PodiumPlace, 0, len(top))

	for _, runner := range top {
		profile, err := discord.FetchProfile(
			ctx,
			c.Session,
			c.GuildID,
			runner.UserID,
		)
		if err != nil {
			return nil, err
		}

		places = append(places, render.PodiumPlace{
			Name:   profile.Name,
			Score:  runner.Distance(),
			Avatar: profile.Avatar,
		})
	}

	return render.Podium(assets.Podium, places)
}
