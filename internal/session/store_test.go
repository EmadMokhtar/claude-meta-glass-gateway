package session

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/claude"
)

const testTTL = 15 * time.Minute

// clock is a fake time source that tests move forward by hand.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newTestStore(maxMessages int) (*Store, *clock) {
	c := &clock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	s := NewStore(testTTL, maxMessages)
	s.now = c.Now
	return s, c
}

func user(text string) claude.Message { return claude.Message{Role: claude.RoleUser, Text: text} }

func assistant(text string) claude.Message {
	return claude.Message{Role: claude.RoleAssistant, Text: text}
}

// runTurn begins a turn on id and commits msgs. It fails the test when
// the session is busy.
func runTurn(t *testing.T, s *Store, id string, msgs ...claude.Message) {
	t.Helper()
	turn, err := s.Begin(id)
	if err != nil {
		t.Fatalf("Begin(%q) error = %v", id, err)
	}
	turn.Commit(msgs...)
}

func history(t *testing.T, s *Store, id string) []claude.Message {
	t.Helper()
	turn, err := s.Begin(id)
	if err != nil {
		t.Fatalf("Begin(%q) error = %v", id, err)
	}
	defer turn.Abort()
	return turn.History()
}

func TestNewSessionIsEmpty(t *testing.T) {
	s, _ := newTestStore(40)
	if got := history(t, s, "a"); len(got) != 0 {
		t.Errorf("history = %+v, want empty", got)
	}
}

func TestCommitAddsTheTurn(t *testing.T) {
	s, _ := newTestStore(40)
	runTurn(t, s, "a", user("Hi"), assistant("Hello."))
	runTurn(t, s, "a", user("Again"), assistant("Yes."))

	want := []claude.Message{user("Hi"), assistant("Hello."), user("Again"), assistant("Yes.")}
	if got := history(t, s, "a"); !reflect.DeepEqual(got, want) {
		t.Errorf("history = %+v, want %+v", got, want)
	}
	if got := history(t, s, "b"); len(got) != 0 {
		t.Errorf("other session history = %+v, want empty", got)
	}
}

func TestAbortKeepsTheHistory(t *testing.T) {
	s, _ := newTestStore(40)
	runTurn(t, s, "a", user("Hi"), assistant("Hello."))

	turn, err := s.Begin("a")
	if err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	turn.Abort()

	want := []claude.Message{user("Hi"), assistant("Hello.")}
	if got := history(t, s, "a"); !reflect.DeepEqual(got, want) {
		t.Errorf("history = %+v, want %+v", got, want)
	}
}

func TestOneTurnAtATime(t *testing.T) {
	tests := []struct {
		name   string
		finish func(*Turn)
	}{
		{name: "commit frees the session", finish: func(t *Turn) { t.Commit(user("q"), assistant("a")) }},
		{name: "abort frees the session", finish: func(t *Turn) { t.Abort() }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := newTestStore(40)
			first, err := s.Begin("a")
			if err != nil {
				t.Fatalf("first Begin() error = %v", err)
			}

			if _, err := s.Begin("a"); !errors.Is(err, ErrBusy) {
				t.Fatalf("second Begin() error = %v, want ErrBusy", err)
			}
			if _, err := s.Begin("b"); err != nil {
				t.Fatalf("Begin() on another session error = %v", err)
			}

			tt.finish(first)
			if _, err := s.Begin("a"); err != nil {
				t.Errorf("Begin() after the turn ended: error = %v", err)
			}
		})
	}
}

func TestFinishingTwiceChangesNothing(t *testing.T) {
	s, _ := newTestStore(40)
	turn, err := s.Begin("a")
	if err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	turn.Commit(user("Hi"), assistant("Hello."))
	turn.Commit(user("Hi"), assistant("Hello."))
	turn.Abort()

	// The second Begin must not be freed by the calls on the old turn.
	second, err := s.Begin("a")
	if err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	turn.Abort()
	if _, err := s.Begin("a"); !errors.Is(err, ErrBusy) {
		t.Errorf("Begin() error = %v, want ErrBusy: an old turn freed the new one", err)
	}
	if got := len(second.History()); got != 2 {
		t.Errorf("history has %d messages, want 2", got)
	}
}

func TestHistoryIsACopy(t *testing.T) {
	s, _ := newTestStore(40)
	runTurn(t, s, "a", user("Hi"), assistant("Hello."))

	turn, err := s.Begin("a")
	if err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	h := turn.History()
	h[0].Text = "changed"
	turn.Abort()

	if got := history(t, s, "a")[0].Text; got != "Hi" {
		t.Errorf("stored text = %q, want Hi", got)
	}
}

func TestSizeLimit(t *testing.T) {
	type turnMsgs = []claude.Message
	tests := []struct {
		name        string
		maxMessages int
		turns       []turnMsgs
		want        []claude.Message
	}{
		{
			name:        "under the limit nothing is removed",
			maxMessages: 4,
			turns:       []turnMsgs{{user("1"), assistant("1")}, {user("2"), assistant("2")}},
			want:        []claude.Message{user("1"), assistant("1"), user("2"), assistant("2")},
		},
		{
			name:        "the oldest turns go first",
			maxMessages: 4,
			turns:       []turnMsgs{{user("1"), assistant("1")}, {user("2"), assistant("2")}, {user("3"), assistant("3")}},
			want:        []claude.Message{user("2"), assistant("2"), user("3"), assistant("3")},
		},
		{
			name:        "a turn is removed whole, never cut",
			maxMessages: 4,
			turns: []turnMsgs{
				{user("1"), assistant("1")},
				{user("2"), assistant("2 call"), user("2 result"), assistant("2 answer")},
			},
			want: []claude.Message{user("2"), assistant("2 call"), user("2 result"), assistant("2 answer")},
		},
		{
			name:        "the newest turn stays even when it is larger than the limit",
			maxMessages: 2,
			turns: []turnMsgs{
				{user("1"), assistant("1")},
				{user("2"), assistant("2 call"), user("2 result"), assistant("2 answer")},
			},
			want: []claude.Message{user("2"), assistant("2 call"), user("2 result"), assistant("2 answer")},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := newTestStore(tt.maxMessages)
			for _, msgs := range tt.turns {
				runTurn(t, s, "a", msgs...)
			}
			if got := history(t, s, "a"); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("history =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func TestExpiry(t *testing.T) {
	tests := []struct {
		name      string
		idle      time.Duration
		wantTurns int
	}{
		{name: "used just before the TTL", idle: testTTL - time.Second, wantTurns: 1},
		{name: "idle for the TTL", idle: testTTL, wantTurns: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, c := newTestStore(40)
			runTurn(t, s, "a", user("Hi"), assistant("Hello."))
			c.Advance(tt.idle)

			if got := len(history(t, s, "a")) / 2; got != tt.wantTurns {
				t.Errorf("history has %d turns, want %d", got, tt.wantTurns)
			}
		})
	}
}

func TestSweep(t *testing.T) {
	s, c := newTestStore(40)
	runTurn(t, s, "old", user("Hi"), assistant("Hello."))
	busy, err := s.Begin("busy")
	if err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	c.Advance(10 * time.Minute)
	runTurn(t, s, "recent", user("Hi"), assistant("Hello."))
	c.Advance(10 * time.Minute)

	if removed := s.Sweep(); removed != 1 {
		t.Errorf("Sweep() removed %d sessions, want 1", removed)
	}
	if got := s.Len(); got != 2 {
		t.Errorf("Len() = %d, want 2 (the busy and the recent session)", got)
	}

	// A busy session is never removed, even long after its start.
	c.Advance(time.Hour)
	s.Sweep()
	busy.Commit(user("q"), assistant("a"))
	if got := len(history(t, s, "busy")); got != 2 {
		t.Errorf("busy session history has %d messages after a long turn, want 2", got)
	}
}

func TestRunSweepsUntilTheContextEnds(t *testing.T) {
	s, c := newTestStore(40)
	runTurn(t, s, "a", user("Hi"), assistant("Hello."))
	c.Advance(testTTL)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		s.Run(ctx, time.Millisecond)
		close(done)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for s.Len() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("Run did not remove the expired session")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after the context ended")
	}
}

func TestDelete(t *testing.T) {
	s, _ := newTestStore(40)
	runTurn(t, s, "a", user("Hi"), assistant("Hello."))

	s.Delete("a")
	s.Delete("never-existed")

	if got := history(t, s, "a"); len(got) != 0 {
		t.Errorf("history after Delete = %+v, want empty", got)
	}
}

func TestDeleteDuringATurn(t *testing.T) {
	s, _ := newTestStore(40)
	runTurn(t, s, "a", user("Hi"), assistant("Hello."))
	running, err := s.Begin("a")
	if err != nil {
		t.Fatalf("Begin() error = %v", err)
	}

	s.Delete("a")

	// The running turn still owns the session, so a second turn must wait.
	if _, err := s.Begin("a"); !errors.Is(err, ErrBusy) {
		t.Fatalf("Begin() during the deleted turn: error = %v, want ErrBusy", err)
	}
	// The old turn ends later. Its result and the old history are gone.
	running.Commit(user("q"), assistant("a"))
	if got := history(t, s, "a"); len(got) != 0 {
		t.Errorf("history = %+v, want empty: the deleted conversation came back", got)
	}
	// The next conversation in the same session works normally.
	runTurn(t, s, "a", user("New"), assistant("Fresh."))
	if got := history(t, s, "a"); len(got) != 2 {
		t.Errorf("history has %d messages after a new turn, want 2", len(got))
	}
}

func TestConcurrentBegin(t *testing.T) {
	s, _ := newTestStore(40)
	var started atomic.Int32
	var wg, attempted sync.WaitGroup
	release := make(chan struct{})
	attempted.Add(50)
	for range 50 {
		wg.Go(func() {
			turn, err := s.Begin("a")
			attempted.Done()
			if err != nil {
				return
			}
			started.Add(1)
			<-release
			turn.Commit(user("q"), assistant("a"))
		})
	}
	// The winner keeps the session busy until every goroutine has tried.
	attempted.Wait()
	close(release)
	wg.Wait()

	if got := started.Load(); got != 1 {
		t.Errorf("%d turns started at the same time, want 1", got)
	}
}
