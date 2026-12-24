package race

import (
	"errors"
	"sync"
)

var ErrAlreadyRunning = errors.New("race: a race is already running in this channel")

type Tracker struct {
	mu    sync.Mutex
	races map[string]*Race
}

func NewTracker() *Tracker {
	return &Tracker{races: make(map[string]*Race)}
}

func (t *Tracker) Add(race *Race) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if _, ok := t.races[race.ChannelID]; ok {
		return ErrAlreadyRunning
	}

	t.races[race.ChannelID] = race

	return nil
}

func (t *Tracker) Remove(channelID string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	delete(t.races, channelID)
}

func (t *Tracker) Find(channelID string) (*Race, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	race, ok := t.races[channelID]

	return race, ok
}
