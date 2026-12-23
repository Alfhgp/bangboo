package race

import "time"

const (
	MinRunners    = 2
	MaxRunners    = 20
	MaxDistance   = 10
	LobbyDuration = time.Minute
)

type Options struct {
	ChannelID  string
	HostID     string
	MaxRunners int
	Goal       int
}

type Race struct {
	ChannelID  string
	HostID     string
	MaxRunners int
	Goal       int
	Animals    []string
	StartsAt   time.Time
}

func New(opts Options) *Race {
	return &Race{
		ChannelID:  opts.ChannelID,
		HostID:     opts.HostID,
		MaxRunners: opts.MaxRunners,
		Goal:       opts.Goal,
		Animals:    pickAnimals(),
		StartsAt:   time.Now().Add(LobbyDuration),
	}
}
