package plugin

import (
	"github.com/alfhgp/bangboo/internal/bangboo"
	"github.com/alfhgp/bangboo/internal/plugin/games"
	"github.com/alfhgp/bangboo/internal/plugin/general"
	"github.com/alfhgp/bangboo/internal/plugin/ranking"
)

func All() []*bangboo.Plugin {
	return []*bangboo.Plugin{
		general.New(),
		games.New(),
		ranking.Plugin,
	}
}
