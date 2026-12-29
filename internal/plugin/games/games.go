package games

import (
	"github.com/alfhgp/bangboo/internal/bangboo"
	"github.com/alfhgp/bangboo/internal/plugin/games/battleroyale"
	"github.com/alfhgp/bangboo/internal/plugin/games/race"
)

func New() *bangboo.Plugin {
	p := &bangboo.Plugin{Name: "games"}

	for _, game := range []*bangboo.Plugin{race.New(), battleroyale.New()} {
		p.Commands = append(p.Commands, game.Commands...)
		p.Components = append(p.Components, game.Components...)
		p.Events = append(p.Events, game.Events...)
	}

	return p
}
