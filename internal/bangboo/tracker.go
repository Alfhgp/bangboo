package bangboo

import (
	"errors"
	"sync"
)

var errAlreadyRunning = errors.New("bangboo: a game is already running in this channel")

type Tracker[T any] struct {
	mu    sync.Mutex
	games map[string]T
}

func NewTracker[T any]() *Tracker[T] {
	return &Tracker[T]{
		games: make(map[string]T),
	}
}

func (t *Tracker[T]) Add(channelID string, game T) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if _, ok := t.games[channelID]; ok {
		return errAlreadyRunning
	}

	t.games[channelID] = game

	return nil
}

func (t *Tracker[T]) Remove(channelID string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	delete(t.games, channelID)
}

func (t *Tracker[T]) Find(channelID string) (T, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	game, ok := t.games[channelID]

	return game, ok
}
