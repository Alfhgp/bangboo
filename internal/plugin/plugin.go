package plugin

import (
	"github.com/alfhgp/bangboo/internal/bangboo"
	"github.com/alfhgp/bangboo/internal/plugin/battleroyale"
	"github.com/alfhgp/bangboo/internal/plugin/general"
	"github.com/alfhgp/bangboo/internal/plugin/race"
)

func All() []*bangboo.Plugin {
	return []*bangboo.Plugin{
		general.Plugin,
		race.Plugin,
		battleroyale.Plugin,
	}
}
