package battle

import (
	"cmp"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	MinPlayers    = 5
	MaxPlayers    = 30
	LobbyIdleTime = time.Minute
	StartDelay    = 3500 * time.Millisecond
	RoundInterval = 4500 * time.Millisecond
	ResultDelay   = 1500 * time.Millisecond
	LogSize       = 25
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
	BotName   string
	GuildName string
}

type Player struct {
	UserID   string
	Username string
	Alive    bool
	Kills    int
}

type Battle struct {
	ID        string
	ChannelID string
	HostID    string
	BotName   string
	GuildName string

	mu          sync.Mutex
	players     []Player
	startsAt    time.Time
	locked      bool
	outcome     chan Outcome
	log         []string
	usedPhrases map[string]bool
	events      int
	respawns    int
	messages    int
}

func New(opts Options) *Battle {
	return &Battle{
		ID:          opts.ID,
		ChannelID:   opts.ChannelID,
		HostID:      opts.HostID,
		BotName:     opts.BotName,
		GuildName:   opts.GuildName,
		startsAt:    time.Now().Add(LobbyIdleTime),
		outcome:     make(chan Outcome, 1),
		usedPhrases: make(map[string]bool),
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

	b.players = append(b.players, Player{UserID: userID, Username: username, Alive: true})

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

func (b *Battle) Round() {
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

func (b *Battle) Finished() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	return len(b.indexes(true)) <= 1
}

func (b *Battle) event() (string, bool) {
	alive := b.indexes(true)

	if len(alive) < minAliveForEvent || b.events >= maxEvents || rand.Float64() >= eventChance {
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

	players := make([]Player, 0, len(alive))
	for _, i := range alive {
		players = append(players, b.players[i])
	}

	return b.fillPhrase(phrase, players), true
}

func (b *Battle) respawn() (string, bool) {
	dead := b.indexes(false)

	if len(dead) < minDeadForRespawn || b.respawns >= maxRespawns || rand.Float64() >= respawnChance {
		return "", false
	}

	revived := dead[rand.IntN(len(dead))]
	b.players[revived].Alive = true
	b.respawns++

	return b.fillPhrase(respawnPhrase, []Player{b.players[revived]}), true
}

func (b *Battle) eliminate() string {
	alive := b.indexes(true)

	victim := alive[rand.IntN(len(alive))]
	b.players[victim].Alive = false

	phrase := b.drawPhrase(killPhrases)
	if phrase == "" {
		phrase = fallbackKillPhrase
	}

	players := []Player{b.players[victim]}

	if strings.Contains(phrase, "{player1}") {
		alive = b.indexes(true)
		killer := alive[rand.IntN(len(alive))]
		b.players[killer].Kills++
		players = append(players, b.players[killer])
	}

	return b.fillPhrase(phrase, players)
}

func (b *Battle) Scoreboard() []Player {
	scoreboard := b.Players()

	slices.SortStableFunc(scoreboard, func(a, b Player) int {
		if a.Alive != b.Alive {
			if a.Alive {
				return -1
			}

			return 1
		}

		return cmp.Compare(b.Kills, a.Kills)
	})

	return scoreboard
}

func (b *Battle) Log() []string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return slices.Clone(b.log[max(0, len(b.log)-LogSize):])
}

func (b *Battle) CountMessage() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.messages++
}

func (b *Battle) Messages() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.messages
}

func (b *Battle) ResetMessages() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.messages = 0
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

func (b *Battle) indexes(alive bool) []int {
	indexes := make([]int, 0, len(b.players))
	for i, player := range b.players {
		if player.Alive == alive {
			indexes = append(indexes, i)
		}
	}

	return indexes
}

func (b *Battle) drawPhrase(phrases []string) string {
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

func (b *Battle) fillPhrase(phrase string, players []Player) string {
	placeholders := []string{"{player}", "{player1}", "{player2}", "{player3}"}

	for i, placeholder := range placeholders[:min(len(placeholders), len(players))] {
		phrase = strings.ReplaceAll(phrase, placeholder, fmt.Sprintf("<@%s>", players[i].UserID))
	}

	phrase = strings.ReplaceAll(phrase, "{bot}", b.BotName)

	return strings.ReplaceAll(phrase, "{guild}", b.GuildName)
}
