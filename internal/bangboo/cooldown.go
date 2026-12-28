package bangboo

import (
	"sync"
	"time"
)

const cooldownSweepInterval = time.Minute

type cooldownKey struct {
	command string
	userID  string
}

type cooldowns struct {
	mu      sync.Mutex
	until   map[cooldownKey]time.Time
	sweptAt time.Time
}

func newCooldowns() *cooldowns {
	return &cooldowns{until: make(map[cooldownKey]time.Time)}
}

func (c *cooldowns) take(key cooldownKey, d time.Duration, now time.Time) (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if now.Sub(c.sweptAt) >= cooldownSweepInterval {
		for key, until := range c.until {
			if !now.Before(until) {
				delete(c.until, key)
			}
		}

		c.sweptAt = now
	}

	if until, ok := c.until[key]; ok && now.Before(until) {
		return until, false
	}

	c.until[key] = now.Add(d)

	return time.Time{}, true
}
