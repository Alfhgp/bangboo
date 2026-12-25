package battle

import (
	"errors"
	"slices"
	"sync"
	"time"
)

const (
	MinPlayers    = 5
	MaxPlayers    = 30
	LobbyIdleTime = time.Minute
)

var ErrFull = errors.New("battle: lobby is full")

type Options struct {
	ID        string
	ChannelID string
	HostID    string
}

type Player struct {
	UserID   string
	Username string
}

type Battle struct {
	ID        string
	ChannelID string
	HostID    string

	mu       sync.Mutex
	players  []Player
	startsAt time.Time
}

func New(opts Options) *Battle {
	return &Battle{
		ID:        opts.ID,
		ChannelID: opts.ChannelID,
		HostID:    opts.HostID,
		startsAt:  time.Now().Add(LobbyIdleTime),
	}
}

func (b *Battle) Toggle(userID, username string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.startsAt = time.Now().Add(LobbyIdleTime)

	i := slices.IndexFunc(b.players, func(player Player) bool {
		return player.UserID == userID
	})

	if i >= 0 {
		b.players = slices.Delete(b.players, i, i+1)
		return nil
	}

	if len(b.players) >= MaxPlayers {
		return ErrFull
	}

	b.players = append(b.players, Player{UserID: userID, Username: username})

	return nil
}

func (b *Battle) Players() []Player {
	b.mu.Lock()
	defer b.mu.Unlock()

	return slices.Clone(b.players)
}

func (b *Battle) StartsAt() time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.startsAt
}
