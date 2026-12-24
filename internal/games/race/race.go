package race

import (
	"cmp"
	"errors"
	"math/rand/v2"
	"slices"
	"sync"
	"time"
)

const (
	MinRunners    = 2
	MaxRunners    = 20
	MaxDistance   = 10
	LobbyDuration = time.Minute
	TickInterval  = 2 * time.Second
	PodiumSize    = 3
)

var stepsInTenths = []int{1, 4, 3, 2, 1, 1, 1, 5, 1}

var (
	ErrLocked           = errors.New("race: lobby is locked")
	ErrNotHost          = errors.New("race: only the host can do this")
	ErrNotEnoughRunners = errors.New("race: not enough runners")
	ErrInvalidAnimal    = errors.New("race: invalid animal")
	ErrAnimalTaken      = errors.New("race: animal already taken")
)

type Outcome int

const (
	Started Outcome = iota
	Cancelled
)

type Options struct {
	ID         string
	ChannelID  string
	HostID     string
	MaxRunners int
	Goal       int
}

type Runner struct {
	UserID   string
	Username string
	Animal   string
	Progress int
}

type Race struct {
	ID         string
	ChannelID  string
	HostID     string
	MaxRunners int
	Goal       int
	Animals    []string
	StartsAt   time.Time

	mu       sync.Mutex
	runners  []Runner
	locked   bool
	outcome  chan Outcome
	messages int
}

func New(opts Options) *Race {
	return &Race{
		ID:         opts.ID,
		ChannelID:  opts.ChannelID,
		HostID:     opts.HostID,
		MaxRunners: opts.MaxRunners,
		Goal:       opts.Goal,
		Animals:    pickAnimals(),
		StartsAt:   time.Now().Add(LobbyDuration),
		outcome:    make(chan Outcome, 1),
	}
}

func (r *Race) Join(userID, username string, position int) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.locked {
		return ErrLocked
	}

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

	r.runners = append(r.runners, runner)

	if len(r.runners) >= r.MaxRunners {
		r.settle(Started)
	}

	return nil
}

func (r *Race) Start(userID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if userID != r.HostID {
		return ErrNotHost
	}

	if len(r.runners) < MinRunners {
		return ErrNotEnoughRunners
	}

	r.settle(Started)

	return nil
}

func (r *Race) Cancel(userID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if userID != r.HostID {
		return ErrNotHost
	}

	r.settle(Cancelled)

	return nil
}

func (r *Race) Wait() Outcome {
	select {
	case outcome := <-r.outcome:
		return outcome
	case <-time.After(time.Until(r.StartsAt)):
		r.mu.Lock()
		r.settle(Started)
		r.mu.Unlock()

		return <-r.outcome
	}
}

func (r *Race) Advance() {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.runners {
		r.runners[i].Progress += stepsInTenths[rand.IntN(len(stepsInTenths))]
	}
}

func (r *Race) Ranking() []Runner {
	ranking := r.Runners()

	slices.SortStableFunc(ranking, func(a, b Runner) int {
		return cmp.Compare(b.Progress, a.Progress)
	})

	return ranking
}

func (r *Race) Finished() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.ContainsFunc(r.runners, func(runner Runner) bool {
		return runner.Progress >= r.Goal*10
	})
}

func (r *Race) CountMessage() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.messages++
}

func (r *Race) Messages() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.messages
}

func (r *Race) ResetMessages() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.messages = 0
}

func (r *Race) Locked() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.locked
}

func (r *Race) settle(outcome Outcome) {
	if r.locked {
		return
	}

	r.locked = true
	r.outcome <- outcome
}

func (r *Race) Runners() []Runner {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.runners)
}
