// Package session keeps the conversation history of each session in memory.
//
// A session is one conversation, named by the session ID that the app
// sends. The history is a list of turns. A turn is the user's message and
// everything Claude answered to it; in Milestone 6 a turn also holds the
// tool call and its result. The store removes whole turns only, so a tool
// call is never separated from its result.
package session

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/claude"
)

// ErrBusy is returned by Begin while another turn of the same session runs.
var ErrBusy = errors.New("a turn is already running in this session")

// Store holds all sessions. It is safe for concurrent use.
type Store struct {
	ttl         time.Duration
	maxMessages int
	now         func() time.Time // replaced in tests

	mu       sync.Mutex
	sessions map[string]*entry
}

type entry struct {
	turns    [][]claude.Message
	lastUsed time.Time
	busy     bool
	// deleted is set when Delete runs during a turn. The running turn then
	// saves nothing, and the session starts empty when the turn ends.
	deleted bool
}

// NewStore returns an empty store. A session that is not used for ttl is
// removed. A history keeps at most maxMessages messages; the oldest turns
// are removed first, but the newest turn always stays.
func NewStore(ttl time.Duration, maxMessages int) *Store {
	return &Store{
		ttl:         ttl,
		maxMessages: maxMessages,
		now:         time.Now,
		sessions:    map[string]*entry{},
	}
}

// Turn is a running turn of one session. End it with exactly one call to
// Commit or Abort; later calls do nothing.
type Turn struct {
	store   *Store
	entry   *entry
	history []claude.Message
	ended   bool
}

// Begin starts a turn in session id and marks the session busy. It creates
// the session when it does not exist or has expired. It returns ErrBusy
// when a turn of this session is already running.
func (s *Store) Begin(id string) (*Turn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	e, ok := s.sessions[id]
	switch {
	case ok && e.busy:
		return nil, ErrBusy
	case !ok || s.expired(e, now):
		e = &entry{}
		s.sessions[id] = e
	}
	e.busy = true
	e.lastUsed = now

	var history []claude.Message
	for _, turn := range e.turns {
		history = append(history, turn...)
	}
	return &Turn{store: s, entry: e, history: history}, nil
}

// History returns the messages of the earlier turns, oldest first. The
// slice is a copy that the caller may change.
func (t *Turn) History() []claude.Message {
	return slices.Clone(t.history)
}

// Commit adds the messages of this turn to the history and ends the turn.
// The first message must be the user's message.
func (t *Turn) Commit(msgs ...claude.Message) {
	t.end(func(e *entry, maxMessages int) {
		e.turns = append(e.turns, slices.Clone(msgs))
		trim(e, maxMessages)
	})
}

// Abort ends the turn and leaves the history as it was before the turn.
func (t *Turn) Abort() {
	t.end(func(*entry, int) {})
}

func (t *Turn) end(change func(e *entry, maxMessages int)) {
	s := t.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if t.ended {
		return
	}
	t.ended = true
	if t.entry.deleted {
		// The app deleted the session during this turn: save nothing.
		t.entry.deleted = false
	} else {
		change(t.entry, s.maxMessages)
	}
	t.entry.busy = false
	t.entry.lastUsed = s.now()
}

// trim removes the oldest turns until the history fits maxMessages,
// but it never removes the newest turn.
func trim(e *entry, maxMessages int) {
	total := 0
	for _, turn := range e.turns {
		total += len(turn)
	}
	drop := 0
	for total > maxMessages && drop < len(e.turns)-1 {
		total -= len(e.turns[drop])
		drop++
	}
	e.turns = slices.Delete(e.turns, 0, drop)
}

// Delete removes the history of session id. A turn that is running keeps
// going, but its result is not saved, and the session stays busy until that
// turn ends, so that two turns never run at the same time in one session.
func (s *Store) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.sessions[id]
	switch {
	case !ok:
	case e.busy:
		e.turns = nil
		e.deleted = true
	default:
		delete(s.sessions, id)
	}
}

// Sweep removes every session that was not used for the TTL and returns
// how many it removed. A session with a running turn is never removed.
func (s *Store) Sweep() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	removed := 0
	for id, e := range s.sessions {
		if !e.busy && s.expired(e, now) {
			delete(s.sessions, id)
			removed++
		}
	}
	return removed
}

// Run calls Sweep every interval until ctx ends. Begin also checks the
// expiry, so the interval only decides how fast memory is freed.
func (s *Store) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.Sweep()
		}
	}
}

// Len returns the number of sessions.
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sessions)
}

func (s *Store) expired(e *entry, now time.Time) bool {
	return !e.busy && now.Sub(e.lastUsed) >= s.ttl
}
