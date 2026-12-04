package claude

import (
	"context"
	"errors"
	"iter"
	"slices"
	"sync"
)

// FakeInputTokens is the input token count in the stop event of TextAnswer.
const FakeInputTokens = 10

// Step is one element of a Fake script.
type Step struct {
	// Event is yielded when Err and Wait are not set.
	Event Event
	// Err, when set, is yielded as the last element of the stream.
	Err error
	// Wait, when set, pauses the stream until the channel is closed or the
	// context ends. Tests use it to keep a turn running.
	Wait <-chan struct{}
}

// Fake is a Client for tests. It replays fixed scripts, one per call, and
// records every request. After the last script, it replays the last one
// again. It respects the context like the real client: when ctx ends, the
// stream ends with a *Error of kind KindCanceled or KindTimeout.
type Fake struct {
	mu       sync.Mutex
	scripts  [][]Step
	requests []Request
}

// NewFake returns a Fake that replays scripts.
func NewFake(scripts ...[]Step) *Fake {
	return &Fake{scripts: scripts}
}

// TextAnswer is the script of a plain answer: one text event per piece,
// then a stop event with stop reason end_turn. The output token count is
// the number of pieces.
func TextAnswer(pieces ...string) []Step {
	steps := textSteps(pieces)
	return append(steps, Step{Event: Event{
		Type:       EventStop,
		StopReason: StopEndTurn,
		Usage:      Usage{InputTokens: FakeInputTokens, OutputTokens: int64(len(pieces))},
	}})
}

// FailAfter is the script of a stream that sends pieces and then fails with err.
func FailAfter(err error, pieces ...string) []Step {
	return append(textSteps(pieces), Step{Err: err})
}

func textSteps(pieces []string) []Step {
	steps := make([]Step, 0, len(pieces)+1)
	for _, p := range pieces {
		steps = append(steps, Step{Event: Event{Type: EventText, Text: p}})
	}
	return steps
}

// Stream implements Client.
func (f *Fake) Stream(ctx context.Context, req Request) iter.Seq2[Event, error] {
	f.mu.Lock()
	req.Messages = slices.Clone(req.Messages)
	f.requests = append(f.requests, req)
	var script []Step
	if n := len(f.scripts); n > 0 {
		script = f.scripts[min(len(f.requests), n)-1]
	}
	f.mu.Unlock()

	return func(yield func(Event, error) bool) {
		if script == nil {
			yield(Event{}, &Error{Kind: KindUpstream, Err: errors.New("fake client has no script")})
			return
		}
		for _, step := range script {
			if err := ctx.Err(); err != nil {
				yield(Event{}, &Error{Kind: KindOf(err), Err: err})
				return
			}
			switch {
			case step.Wait != nil:
				select {
				case <-step.Wait:
				case <-ctx.Done():
					yield(Event{}, &Error{Kind: KindOf(ctx.Err()), Err: ctx.Err()})
					return
				}
			case step.Err != nil:
				yield(Event{}, step.Err)
				return
			default:
				if !yield(step.Event, nil) {
					return
				}
			}
		}
	}
}

// Requests returns a copy of the requests that Stream received, in order.
func (f *Fake) Requests() []Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.requests)
}
