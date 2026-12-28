package battleroyale

import (
	"cmp"
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	minPlayers    = 5
	maxPlayers    = 30
	lobbyIdleTime = time.Minute
	maxLobbyTime  = 5 * time.Minute
	startDelay    = 3500 * time.Millisecond
	roundInterval = 4500 * time.Millisecond
	resultDelay   = 1500 * time.Millisecond
	logSize       = 25
)

const (
	maxEvents         = 10
	maxRespawns       = 5
	minAliveForEvent  = 4
	minDeadForRespawn = 4
	eventChance       = 3.0 / 9
	respawnChance     = 4.0 / 9
)

const fallbackKillPhrase = "{player} foi eliminado."

type outcome int

const (
	outcomeUnknown outcome = iota
	outcomeStarted
	outcomeCancelled
)

type options struct {
	ID        string
	ChannelID string
	HostID    string
	BotName   string
	GuildName string
}

type player struct {
	UserID  string
	IsAlive bool
	Kills   int
}

type battle struct {
	ID        string
	ChannelID string
	HostID    string
	BotName   string
	GuildName string

	mu          sync.Mutex
	players     []player
	startsAt    time.Time
	deadline    time.Time
	isLocked    bool
	outcome     chan outcome
	log         []string
	usedPhrases map[string]bool
	events      int
	respawns    int
	messages    int
}

func newBattle(opts options) *battle {
	now := time.Now()

	return &battle{
		ID:          opts.ID,
		ChannelID:   opts.ChannelID,
		HostID:      opts.HostID,
		BotName:     opts.BotName,
		GuildName:   opts.GuildName,
		startsAt:    now.Add(lobbyIdleTime),
		deadline:    now.Add(maxLobbyTime),
		outcome:     make(chan outcome, 1),
		usedPhrases: make(map[string]bool),
	}
}

func (b *battle) Toggle(userID string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.isLocked {
		return
	}

	b.startsAt = time.Now().Add(lobbyIdleTime)
	if b.startsAt.After(b.deadline) {
		b.startsAt = b.deadline
	}

	i := slices.IndexFunc(b.players, func(player player) bool {
		return player.UserID == userID
	})

	if i >= 0 {
		b.players = slices.Delete(b.players, i, i+1)
		return
	}

	b.players = append(b.players, player{UserID: userID, IsAlive: true})

	if len(b.players) >= maxPlayers {
		b.settle(outcomeStarted)
	}
}

func (b *battle) Start(userID string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if userID == b.HostID && len(b.players) >= minPlayers {
		b.settle(outcomeStarted)
	}
}

func (b *battle) Cancel(userID string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if userID == b.HostID {
		b.settle(outcomeCancelled)
	}
}

func (b *battle) Wait(ctx context.Context) (outcome, error) {
	for {
		if outcome, ok, err := b.waitUntilStart(ctx); ok || err != nil {
			return outcome, err
		}
	}
}

func (b *battle) waitUntilStart(ctx context.Context) (outcome, bool, error) {
	timer := time.NewTimer(time.Until(b.StartsAt()))
	defer timer.Stop()

	select {
	case outcome := <-b.outcome:
		return outcome, true, nil
	case <-ctx.Done():
		b.mu.Lock()
		b.settle(outcomeCancelled)
		b.mu.Unlock()

		return outcomeCancelled, true, ctx.Err()
	case <-timer.C:
		b.mu.Lock()

		if time.Now().Before(b.startsAt) {
			b.mu.Unlock()
			return outcomeUnknown, false, nil
		}

		b.settle(outcomeStarted)
		b.mu.Unlock()

		return <-b.outcome, true, nil
	}
}

func (b *battle) Players() []player {
	b.mu.Lock()
	defer b.mu.Unlock()

	return slices.Clone(b.players)
}

func (b *battle) StartsAt() time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.startsAt
}

func (b *battle) Round() {
	b.mu.Lock()
	defer b.mu.Unlock()

	if entry, ok := b.event(); ok {
		b.log = append(b.log, entry)
		return
	}

	if entry, ok := b.respawn(); ok {
		b.log = append(b.log, entry)
		return
	}

	b.log = append(b.log, b.eliminate())
}

func (b *battle) Finished() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	return len(b.indexes(true)) <= 1
}

func (b *battle) event() (string, bool) {
	alive := b.indexes(true)

	canHappen := len(alive) >= minAliveForEvent && b.events < maxEvents
	if !canHappen || rand.Float64() >= eventChance {
		return "", false
	}

	phrase := b.drawPhrase(eventPhrases)
	if phrase == "" {
		return "", false
	}

	b.events++

	rand.Shuffle(len(alive), func(i, j int) {
		alive[i], alive[j] = alive[j], alive[i]
	})

	players := make([]player, 0, len(alive))
	for _, i := range alive {
		players = append(players, b.players[i])
	}

	return b.fillPhrase(phrase, players), true
}

func (b *battle) respawn() (string, bool) {
	dead := b.indexes(false)

	canHappen := len(dead) >= minDeadForRespawn && b.respawns < maxRespawns
	if !canHappen || rand.Float64() >= respawnChance {
		return "", false
	}

	revived := dead[rand.IntN(len(dead))]
	b.players[revived].IsAlive = true
	b.respawns++

	return b.fillPhrase(respawnPhrase, []player{b.players[revived]}), true
}

func (b *battle) eliminate() string {
	alive := b.indexes(true)

	victim := alive[rand.IntN(len(alive))]
	b.players[victim].IsAlive = false

	phrase := b.drawPhrase(killPhrases)
	if phrase == "" {
		phrase = fallbackKillPhrase
	}

	players := []player{b.players[victim]}

	if strings.Contains(phrase, "{player1}") {
		alive = b.indexes(true)
		killer := alive[rand.IntN(len(alive))]
		b.players[killer].Kills++
		players = append(players, b.players[killer])
	}

	return b.fillPhrase(phrase, players)
}

func (b *battle) Scoreboard() []player {
	scoreboard := b.Players()

	slices.SortStableFunc(scoreboard, func(a, b player) int {
		if a.IsAlive != b.IsAlive {
			if a.IsAlive {
				return -1
			}

			return 1
		}

		return cmp.Compare(b.Kills, a.Kills)
	})

	return scoreboard
}

func (b *battle) Log() []string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return slices.Clone(b.log[max(0, len(b.log)-logSize):])
}

func (b *battle) CountMessage() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.messages++
}

func (b *battle) Messages() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.messages
}

func (b *battle) ResetMessages() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.messages = 0
}

func (b *battle) IsLocked() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.isLocked
}

func (b *battle) settle(outcome outcome) {
	if b.isLocked {
		return
	}

	b.isLocked = true
	b.outcome <- outcome
}

func (b *battle) indexes(alive bool) []int {
	indexes := make([]int, 0, len(b.players))
	for i, player := range b.players {
		if player.IsAlive == alive {
			indexes = append(indexes, i)
		}
	}

	return indexes
}

func (b *battle) drawPhrase(phrases []string) string {
	unused := slices.DeleteFunc(slices.Clone(phrases), func(phrase string) bool {
		return b.usedPhrases[phrase]
	})

	if len(unused) == 0 {
		return ""
	}

	phrase := unused[rand.IntN(len(unused))]
	b.usedPhrases[phrase] = true

	return phrase
}

func (b *battle) fillPhrase(phrase string, players []player) string {
	placeholders := []string{"{player}", "{player1}", "{player2}", "{player3}"}

	for i, placeholder := range placeholders[:min(len(placeholders), len(players))] {
		phrase = strings.ReplaceAll(phrase, placeholder, fmt.Sprintf("<@%s>", players[i].UserID))
	}

	phrase = strings.ReplaceAll(phrase, "{bot}", b.BotName)

	return strings.ReplaceAll(phrase, "{guild}", b.GuildName)
}
