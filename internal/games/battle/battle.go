package battle

import "time"

const (
	MinPlayers    = 5
	MaxPlayers    = 30
	LobbyIdleTime = time.Minute
)

type Options struct {
	ChannelID string
	HostID    string
}

type Battle struct {
	ChannelID string
	HostID    string
	StartsAt  time.Time
}

func New(opts Options) *Battle {
	return &Battle{
		ChannelID: opts.ChannelID,
		HostID:    opts.HostID,
		StartsAt:  time.Now().Add(LobbyIdleTime),
	}
}
