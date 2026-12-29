package race

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"
)

const (
	minRunners    = 2
	maxRunners    = 20
	maxDistance   = 10
	lobbyIdleTime = time.Minute
	maxLobbyTime  = 5 * time.Minute
	tickInterval  = 2 * time.Second
	podiumSize    = 3
)

var stepsInTenths = []int{1, 4, 3, 2, 1, 1, 1, 5, 1}

var (
	errLocked        = errors.New("race: lobby is locked")
	errInvalidAnimal = errors.New("race: invalid animal")
	errAnimalTaken   = errors.New("race: animal already taken")
)

type outcome int

const (
	outcomeUnknown outcome = iota
	outcomeStarted
	outcomeCancelled
)

type options struct {
	ID            string
	ChannelID     string
	HostID        string
	HostName      string
	HostAvatarURL string
	MaxRunners    int
	Goal          int
}

type runner struct {
	UserID   string
	Animal   string
	Progress int
}

func (r runner) Distance() string {
	return fmt.Sprintf("%.2f", float64(r.Progress)/10)
}

type race struct {
	ID            string
	ChannelID     string
	HostID        string
	HostName      string
	HostAvatarURL string
	MaxRunners    int
	Goal          int
	Animals       []string

	mu       sync.Mutex
	runners  []runner
	startsAt time.Time
	deadline time.Time
	isLocked bool
	outcome  chan outcome
}

func newRace(opts options) *race {
	now := time.Now()

	return &race{
		ID:            opts.ID,
		ChannelID:     opts.ChannelID,
		HostID:        opts.HostID,
		HostName:      opts.HostName,
		HostAvatarURL: opts.HostAvatarURL,
		MaxRunners:    opts.MaxRunners,
		Goal:          opts.Goal,
		Animals:       pickAnimals(),
		startsAt:      now.Add(lobbyIdleTime),
		deadline:      now.Add(maxLobbyTime),
		outcome:       make(chan outcome, 1),
	}
}

func (r *race) Join(userID string, position int) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.isLocked {
		return errLocked
	}

	if position < 0 || position >= len(r.Animals) {
		return errInvalidAnimal
	}

	animal := r.Animals[position]
	taken := slices.ContainsFunc(r.runners, func(runner runner) bool {
		return runner.Animal == animal
	})

	if taken {
		return errAnimalTaken
	}

	r.extendLobby()

	joined := runner{UserID: userID, Animal: animal}

	i := slices.IndexFunc(r.runners, func(runner runner) bool {
		return runner.UserID == userID
	})

	if i >= 0 {
		r.runners[i] = joined
		return nil
	}

	r.runners = append(r.runners, joined)

	if len(r.runners) >= r.MaxRunners {
		r.settle(outcomeStarted)
	}

	return nil
}

func (r *race) Start(userID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if userID == r.HostID && len(r.runners) >= minRunners {
		r.settle(outcomeStarted)
	}
}

func (r *race) Cancel(userID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if userID == r.HostID {
		r.settle(outcomeCancelled)
	}
}

func (r *race) Wait(ctx context.Context) (outcome, error) {
	for {
		if outcome, ok, err := r.waitUntilStart(ctx); ok || err != nil {
			return outcome, err
		}
	}
}

func (r *race) waitUntilStart(ctx context.Context) (outcome, bool, error) {
	timer := time.NewTimer(time.Until(r.StartsAt()))
	defer timer.Stop()

	select {
	case outcome := <-r.outcome:
		return outcome, true, nil
	case <-ctx.Done():
		r.mu.Lock()
		r.settle(outcomeCancelled)
		r.mu.Unlock()

		return outcomeCancelled, true, ctx.Err()
	case <-timer.C:
		r.mu.Lock()

		if time.Now().Before(r.startsAt) {
			r.mu.Unlock()
			return outcomeUnknown, false, nil
		}

		r.settle(outcomeStarted)
		r.mu.Unlock()

		return <-r.outcome, true, nil
	}
}

func (r *race) StartsAt() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.startsAt
}

func (r *race) extendLobby() {
	r.startsAt = time.Now().Add(lobbyIdleTime)
	if r.startsAt.After(r.deadline) {
		r.startsAt = r.deadline
	}
}

func (r *race) Advance() {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.runners {
		r.runners[i].Progress += stepsInTenths[rand.IntN(len(stepsInTenths))]
	}
}

func (r *race) Ranking() []runner {
	ranking := r.Runners()

	slices.SortStableFunc(ranking, func(a, b runner) int {
		return cmp.Compare(b.Progress, a.Progress)
	})

	return ranking
}

func (r *race) Finished() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.ContainsFunc(r.runners, func(runner runner) bool {
		return runner.Progress >= r.Goal*10
	})
}

func (r *race) IsLocked() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.isLocked
}

func (r *race) settle(outcome outcome) {
	if r.isLocked {
		return
	}

	r.isLocked = true
	r.outcome <- outcome
}

func (r *race) Runners() []runner {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.runners)
}
