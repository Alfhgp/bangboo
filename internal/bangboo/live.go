package bangboo

import (
	"fmt"
	"sync"

	"github.com/alfhgp/bangboo/internal/discord"
)

const liveResendAfter = 7

type liveRegistry struct {
	mu       sync.Mutex
	channels map[string]map[*LiveMessage]struct{}
}

func newLiveRegistry() *liveRegistry {
	return &liveRegistry{channels: make(map[string]map[*LiveMessage]struct{})}
}

func (r *liveRegistry) add(m *LiveMessage) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.channels[m.channelID] == nil {
		r.channels[m.channelID] = make(map[*LiveMessage]struct{})
	}

	r.channels[m.channelID][m] = struct{}{}
}

func (r *liveRegistry) remove(m *LiveMessage) {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.channels[m.channelID], m)

	if len(r.channels[m.channelID]) == 0 {
		delete(r.channels, m.channelID)
	}
}

func (r *liveRegistry) bump(channelID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for m := range r.channels[channelID] {
		m.bump()
	}
}

type LiveMessage struct {
	c         *Context
	channelID string

	mu       sync.Mutex
	id       string
	unseen   int
	isClosed bool
}

func (c *Context) SendLive(r Response) (*LiveMessage, error) {
	msg, err := c.Send(r)
	if err != nil {
		return nil, err
	}

	m := &LiveMessage{c: c, channelID: c.ChannelID, id: msg.ID}
	c.live.add(m)

	return m, nil
}

func (m *LiveMessage) Update(r Response) error {
	m.mu.Lock()
	id, buried := m.id, m.unseen >= liveResendAfter
	m.mu.Unlock()

	if buried {
		if err := m.c.DeleteMessage(id); err != nil {
			return fmt.Errorf("delete live message: %w", err)
		}
	} else {
		err := m.c.EditMessage(id, r)
		if err == nil {
			return nil
		}

		if !discord.IsUnknownMessage(err) {
			return fmt.Errorf("edit live message: %w", err)
		}
	}

	msg, err := m.c.Send(r)
	if err != nil {
		return fmt.Errorf("resend live message: %w", err)
	}

	m.mu.Lock()
	m.id, m.unseen = msg.ID, 0
	m.mu.Unlock()

	return nil
}

func (m *LiveMessage) Close() error {
	m.mu.Lock()
	id, isClosed := m.id, m.isClosed
	m.isClosed = true
	m.mu.Unlock()

	if isClosed {
		return nil
	}

	m.c.live.remove(m)

	return m.c.DeleteMessage(id)
}

func (m *LiveMessage) bump() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.unseen++
}
