package race

import (
	"errors"
	"slices"
	"sync"
	"time"
)

const (
	MinRunners    = 2
	MaxRunners    = 20
	MaxDistance   = 10
	LobbyDuration = time.Minute
)

var (
	ErrFull          = errors.New("race: lobby is full")
	ErrInvalidAnimal = errors.New("race: invalid animal")
	ErrAnimalTaken   = errors.New("race: animal already taken")
)

type Options struct {
	ChannelID  string
	HostID     string
	MaxRunners int
	Goal       int
}

type Runner struct {
	UserID   string
	Username string
	Animal   string
}

type Race struct {
	ChannelID  string
	HostID     string
	MaxRunners int
	Goal       int
	Animals    []string
	StartsAt   time.Time

	mu      sync.Mutex
	runners []Runner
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

func (r *Race) Join(userID, username string, position int) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if position < 0 || position >= len(r.Animals) {
		return ErrInvalidAnimal
	}

	animal := r.Animals[position]
	taken := slices.ContainsFunc(r.runners, func(runner Runner) bool {
		return runner.Animal == animal
	})

	if taken {
		return ErrAnimalTaken
	}

	runner := Runner{UserID: userID, Username: username, Animal: animal}

	i := slices.IndexFunc(r.runners, func(runner Runner) bool {
		return runner.UserID == userID
	})

	if i >= 0 {
		r.runners[i] = runner
		return nil
	}

	if len(r.runners) >= r.MaxRunners {
		return ErrFull
	}

	r.runners = append(r.runners, runner)

	return nil
}

func (r *Race) Runners() []Runner {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.runners)
}
