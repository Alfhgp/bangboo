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

var (
	ErrLocked           = errors.New("battle: lobby is locked")
	ErrNotHost          = errors.New("battle: only the host can do this")
	ErrNotEnoughPlayers = errors.New("battle: not enough players")
)

type Outcome int

const (
	Started Outcome = iota
	Cancelled
)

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
	locked   bool
	outcome  chan Outcome
}

func New(opts Options) *Battle {
	return &Battle{
		ID:        opts.ID,
		ChannelID: opts.ChannelID,
		HostID:    opts.HostID,
		startsAt:  time.Now().Add(LobbyIdleTime),
		outcome:   make(chan Outcome, 1),
	}
}

func (b *Battle) Toggle(userID, username string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.locked {
		return ErrLocked
	}

	b.startsAt = time.Now().Add(LobbyIdleTime)

	i := slices.IndexFunc(b.players, func(player Player) bool {
		return player.UserID == userID
	})

	if i >= 0 {
		b.players = slices.Delete(b.players, i, i+1)
		return nil
	}

	b.players = append(b.players, Player{UserID: userID, Username: username})

	if len(b.players) >= MaxPlayers {
		b.settle(Started)
	}

	return nil
}

func (b *Battle) Start(userID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if userID != b.HostID {
		return ErrNotHost
	}

	if len(b.players) < MinPlayers {
		return ErrNotEnoughPlayers
	}

	b.settle(Started)

	return nil
}

func (b *Battle) Cancel(userID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if userID != b.HostID {
		return ErrNotHost
	}

	b.settle(Cancelled)

	return nil
}

func (b *Battle) Wait() Outcome {
	for {
		select {
		case outcome := <-b.outcome:
			return outcome
		case <-time.After(time.Until(b.StartsAt())):
			b.mu.Lock()

			if time.Now().Before(b.startsAt) {
				b.mu.Unlock()
				continue
			}

			b.settle(Started)
			b.mu.Unlock()

			return <-b.outcome
		}
	}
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

func (b *Battle) Locked() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.locked
}

func (b *Battle) settle(outcome Outcome) {
	if b.locked {
		return
	}

	b.locked = true
	b.outcome <- outcome
}
