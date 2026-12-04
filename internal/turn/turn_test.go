package turn

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/claude"
	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/session"
)

const (
	testSystem  = "You are a voice assistant."
	testSession = "session-1"
)

type sentEvent struct {
	name string
	data any
}

// recorder is an Emitter that keeps the events. failOn makes the write of
// the named event fail, like a write to a closed connection. onEvent runs
// after each successful write.
type recorder struct {
	mu      sync.Mutex
	events  []sentEvent
	failOn  string
	onEvent func(name string)
}

func (r *recorder) Event(name string, data any) error {
	if name == r.failOn {
		return errors.New("write: broken pipe")
	}
	r.mu.Lock()
	r.events = append(r.events, sentEvent{name: name, data: data})
	r.mu.Unlock()
	if r.onEvent != nil {
		r.onEvent(name)
	}
	return nil
}

func (r *recorder) names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var names []string
	for _, e := range r.events {
		names = append(names, e.name)
	}
	return names
}

func (r *recorder) last() sentEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.events[len(r.events)-1]
}

func newTestService(client claude.Client, timeout time.Duration) (*Service, *session.Store) {
	store := session.NewStore(time.Hour, 40)
	return NewService(client, store, testSystem, timeout), store
}

func run(t *testing.T, svc *Service, text string, out *recorder) Result {
	t.Helper()
	tr, err := svc.Begin(testSession)
	if err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	return tr.Run(t.Context(), text, out)
}

func storedHistory(t *testing.T, store *session.Store) []claude.Message {
	t.Helper()
	tr, err := store.Begin(testSession)
	if err != nil {
		t.Fatalf("store.Begin() error = %v", err)
	}
	defer tr.Abort()
	return tr.History()
}

func user(text string) claude.Message { return claude.Message{Role: claude.RoleUser, Text: text} }

func assistant(text string) claude.Message {
	return claude.Message{Role: claude.RoleAssistant, Text: text}
}

func TestTextTurn(t *testing.T) {
	fake := claude.NewFake(claude.TextAnswer("Hello", " there."))
	svc, store := newTestService(fake, time.Minute)
	out := &recorder{}

	res := run(t, svc, "Say hello.", out)

	if got, want := out.names(), []string{EventTurn, EventDelta, EventDelta, EventDone}; !reflect.DeepEqual(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	if got := out.events[0].data; got != (StartData{TurnID: res.TurnID}) || !strings.HasPrefix(res.TurnID, "turn_") {
		t.Errorf("turn event = %+v, result turn ID %q", got, res.TurnID)
	}
	if got := out.events[1].data; got != (DeltaData{Text: "Hello"}) {
		t.Errorf("first delta = %+v", got)
	}
	done, ok := out.last().data.(DoneData)
	if !ok {
		t.Fatalf("done data has type %T", out.last().data)
	}
	if done.StopReason != claude.StopEndTurn || done.Usage != (UsageData{InputTokens: claude.FakeInputTokens, OutputTokens: 2}) {
		t.Errorf("done = %+v", done)
	}
	if done.TimingMS.FirstToken == nil || done.TimingMS.Total < *done.TimingMS.FirstToken {
		t.Errorf("timing = %+v, want first_token set and not after total", done.TimingMS)
	}

	if res.Outcome != OutcomeDone || !res.Saved || res.StopReason != claude.StopEndTurn {
		t.Errorf("result = %+v", res)
	}
	want := []claude.Message{user("Say hello."), assistant("Hello there.")}
	if got := storedHistory(t, store); !reflect.DeepEqual(got, want) {
		t.Errorf("history = %+v, want %+v", got, want)
	}

	reqs := fake.Requests()
	if len(reqs) != 1 || reqs[0].System != testSystem || !reflect.DeepEqual(reqs[0].Messages, []claude.Message{user("Say hello.")}) {
		t.Errorf("request = %+v", reqs)
	}
}

func TestSecondTurnSendsTheHistory(t *testing.T) {
	fake := claude.NewFake(claude.TextAnswer("Hi, Lina."), claude.TextAnswer("Lina."))
	svc, _ := newTestService(fake, time.Minute)

	run(t, svc, "My name is Lina.", &recorder{})
	run(t, svc, "What is my name?", &recorder{})

	reqs := fake.Requests()
	want := []claude.Message{user("My name is Lina."), assistant("Hi, Lina."), user("What is my name?")}
	if len(reqs) != 2 || !reflect.DeepEqual(reqs[1].Messages, want) {
		t.Errorf("second request messages = %+v, want %+v", reqs[1].Messages, want)
	}
}

func TestFailedTurns(t *testing.T) {
	overloaded := &claude.Error{Kind: claude.KindOverloaded, Err: errors.New("overloaded_error")}
	upstream := &claude.Error{Kind: claude.KindUpstream, Err: errors.New("invalid x-api-key")}
	never := make(chan struct{})

	tests := []struct {
		name       string
		script     []claude.Step
		timeout    time.Duration
		wantEvents []string
		wantCode   string
	}{
		{
			name:       "overloaded in the middle of the stream",
			script:     claude.FailAfter(overloaded, "The label"),
			wantEvents: []string{EventTurn, EventDelta, EventError},
			wantCode:   CodeUpstreamOverloaded,
		},
		{
			name:       "other upstream error before any text",
			script:     claude.FailAfter(upstream),
			wantEvents: []string{EventTurn, EventError},
			wantCode:   CodeUpstreamError,
		},
		{
			name:       "upstream timeout",
			script:     []claude.Step{{Event: claude.Event{Type: claude.EventText, Text: "Let me"}}, {Wait: never}},
			timeout:    20 * time.Millisecond,
			wantEvents: []string{EventTurn, EventDelta, EventError},
			wantCode:   CodeTimeout,
		},
		{
			name:       "stream ends without a stop event",
			script:     []claude.Step{{Event: claude.Event{Type: claude.EventText, Text: "Half"}}},
			wantEvents: []string{EventTurn, EventDelta, EventError},
			wantCode:   CodeUpstreamError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			timeout := tt.timeout
			if timeout == 0 {
				timeout = time.Minute
			}
			svc, store := newTestService(claude.NewFake(claude.TextAnswer("First."), tt.script), timeout)
			run(t, svc, "First question", &recorder{})
			out := &recorder{}

			res := run(t, svc, "Second question", out)

			if got := out.names(); !reflect.DeepEqual(got, tt.wantEvents) {
				t.Errorf("events = %v, want %v", got, tt.wantEvents)
			}
			if got, ok := out.last().data.(ErrorData); !ok || got.Code != tt.wantCode || got.Message == "" {
				t.Errorf("error event = %+v, want code %q and a message", out.last().data, tt.wantCode)
			}
			if res.Outcome != OutcomeError || res.ErrorCode != tt.wantCode || res.Saved || res.Err == nil {
				t.Errorf("result = %+v", res)
			}
			// The failed turn is removed; the first turn stays.
			want := []claude.Message{user("First question"), assistant("First.")}
			if got := storedHistory(t, store); !reflect.DeepEqual(got, want) {
				t.Errorf("history = %+v, want %+v", got, want)
			}
		})
	}
}

func TestRefusalIsNotSaved(t *testing.T) {
	script := []claude.Step{{Event: claude.Event{Type: claude.EventStop, StopReason: claude.StopRefusal}}}
	svc, store := newTestService(claude.NewFake(script), time.Minute)
	out := &recorder{}

	res := run(t, svc, "Something", out)

	if got := out.last().data.(DoneData).StopReason; got != claude.StopRefusal {
		t.Errorf("done stop_reason = %q, want refusal", got)
	}
	if done := out.last().data.(DoneData); done.TimingMS.FirstToken != nil {
		t.Errorf("first_token = %v, want it left out when no text came", *done.TimingMS.FirstToken)
	}
	if res.Outcome != OutcomeDone || res.Saved {
		t.Errorf("result = %+v, want done and not saved", res)
	}
	if got := storedHistory(t, store); len(got) != 0 {
		t.Errorf("history = %+v, want empty", got)
	}
}

func TestMaxTokensIsSaved(t *testing.T) {
	script := []claude.Step{
		{Event: claude.Event{Type: claude.EventText, Text: "A long"}},
		{Event: claude.Event{Type: claude.EventStop, StopReason: claude.StopMaxTokens}},
	}
	svc, store := newTestService(claude.NewFake(script), time.Minute)

	res := run(t, svc, "Tell me everything.", &recorder{})

	if !res.Saved || res.StopReason != claude.StopMaxTokens {
		t.Errorf("result = %+v, want saved with max_tokens", res)
	}
	want := []claude.Message{user("Tell me everything."), assistant("A long")}
	if got := storedHistory(t, store); !reflect.DeepEqual(got, want) {
		t.Errorf("history = %+v, want %+v", got, want)
	}
}

// TestInterruptedTurn covers barge-in: the app closes the connection while
// Claude still answers. The call to Claude must stop, and the text that was
// already sent becomes the assistant message.
func TestInterruptedTurn(t *testing.T) {
	never := make(chan struct{})
	tests := []struct {
		name        string
		script      []claude.Step
		cancelAfter string // cancel the request context after this event
		failOn      string // or fail the write of this event
		wantHistory []claude.Message
	}{
		{
			name:        "connection closed after the first piece",
			script:      []claude.Step{{Event: claude.Event{Type: claude.EventText, Text: "It is a"}}, {Wait: never}},
			cancelAfter: EventDelta,
			wantHistory: []claude.Message{user("What is this?"), assistant("It is a")},
		},
		{
			name:        "connection closed before any text",
			script:      []claude.Step{{Wait: never}},
			cancelAfter: EventTurn,
			wantHistory: nil,
		},
		{
			name:        "write of a piece fails",
			script:      claude.TextAnswer("It is", " a cup."),
			failOn:      EventDelta,
			wantHistory: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, store := newTestService(claude.NewFake(tt.script), time.Minute)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			out := &recorder{failOn: tt.failOn}
			if tt.cancelAfter != "" {
				out.onEvent = func(name string) {
					if name == tt.cancelAfter {
						cancel()
					}
				}
			}

			tr, err := svc.Begin(testSession)
			if err != nil {
				t.Fatalf("Begin() error = %v", err)
			}
			done := make(chan Result)
			go func() { done <- tr.Run(ctx, "What is this?", out) }()
			var res Result
			select {
			case res = <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("Run did not return after the connection closed")
			}

			if res.Outcome != OutcomeInterrupted {
				t.Errorf("outcome = %q, want interrupted", res.Outcome)
			}
			for _, name := range out.names() {
				if name == EventDone || name == EventError {
					t.Errorf("sent a %s event to a closed connection", name)
				}
			}
			if got := storedHistory(t, store); !reflect.DeepEqual(got, tt.wantHistory) {
				t.Errorf("history = %+v, want %+v", got, tt.wantHistory)
			}
		})
	}
}

func TestSessionBusy(t *testing.T) {
	release := make(chan struct{})
	svc, _ := newTestService(claude.NewFake([]claude.Step{{Wait: release}}), time.Minute)
	first, err := svc.Begin(testSession)
	if err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	done := make(chan struct{})
	go func() {
		first.Run(t.Context(), "First", &recorder{})
		close(done)
	}()

	if _, err := svc.Begin(testSession); !errors.Is(err, session.ErrBusy) {
		t.Errorf("second Begin() error = %v, want session.ErrBusy", err)
	}
	close(release)
	<-done
}

// TestSessionIsFreeBeforeTheLastEvent checks that the app can start the
// next turn as soon as it reads "done" or "error".
func TestSessionIsFreeBeforeTheLastEvent(t *testing.T) {
	for _, script := range map[string][]claude.Step{
		"done":  claude.TextAnswer("Hi."),
		"error": claude.FailAfter(errors.New("boom")),
	} {
		svc, store := newTestService(claude.NewFake(script), time.Minute)
		var beginErr error
		out := &recorder{onEvent: func(name string) {
			if name == EventDone || name == EventError {
				tr, err := store.Begin(testSession)
				beginErr = err
				if err == nil {
					tr.Abort()
				}
			}
		}}

		run(t, svc, "Hi", out)

		if beginErr != nil {
			t.Errorf("after %s: Begin() error = %v, want the session free", out.last().name, beginErr)
		}
	}
}
