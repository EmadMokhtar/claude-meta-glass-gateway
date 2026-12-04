package claude

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestFakeReplaysScripts(t *testing.T) {
	boom := &Error{Kind: KindOverloaded, Err: errors.New("overloaded")}
	fake := NewFake(
		TextAnswer("Hello", " there."),
		FailAfter(boom, "The label"),
	)

	first := collect(t.Context(), fake, Request{Messages: []Message{{Role: RoleUser, Text: "one"}}})
	second := collect(t.Context(), fake, Request{Messages: []Message{{Role: RoleUser, Text: "two"}}})
	third := collect(t.Context(), fake, Request{})

	wantFirst := []Event{
		{Type: EventText, Text: "Hello"},
		{Type: EventText, Text: " there."},
		{Type: EventStop, StopReason: StopEndTurn, Usage: Usage{InputTokens: FakeInputTokens, OutputTokens: 2}},
	}
	if !reflect.DeepEqual(first.events, wantFirst) || first.err != nil {
		t.Errorf("first call = %+v, %v; want %+v", first.events, first.err, wantFirst)
	}
	if len(second.events) != 1 || !errors.Is(second.err, boom) {
		t.Errorf("second call = %+v, %v; want one event and the error", second.events, second.err)
	}
	if !reflect.DeepEqual(third, second) {
		t.Errorf("third call = %+v, want the last script again: %+v", third, second)
	}

	requests := fake.Requests()
	if len(requests) != 3 || requests[0].Messages[0].Text != "one" || requests[1].Messages[0].Text != "two" {
		t.Errorf("requests = %+v", requests)
	}
}

func TestFakeKeepsACopyOfTheRequest(t *testing.T) {
	fake := NewFake(TextAnswer("ok"))
	msgs := []Message{{Role: RoleUser, Text: "original"}}

	collect(t.Context(), fake, Request{Messages: msgs})
	msgs[0].Text = "changed by the caller"

	if got := fake.Requests()[0].Messages[0].Text; got != "original" {
		t.Errorf("recorded text = %q, want original", got)
	}
}

func TestFakeWaitStep(t *testing.T) {
	t.Run("release", func(t *testing.T) {
		release := make(chan struct{})
		fake := NewFake([]Step{{Event: Event{Type: EventText, Text: "a"}}, {Wait: release}, {Event: Event{Type: EventText, Text: "b"}}})
		done := make(chan streamResult)
		go func() { done <- collect(t.Context(), fake, Request{}) }()

		select {
		case <-done:
			t.Fatal("the stream did not wait")
		case <-time.After(20 * time.Millisecond):
		}
		close(release)
		if res := <-done; len(res.events) != 2 || res.err != nil {
			t.Errorf("result = %+v, want two events", res)
		}
	})

	t.Run("cancel while waiting", func(t *testing.T) {
		fake := NewFake([]Step{{Event: Event{Type: EventText, Text: "a"}}, {Wait: make(chan struct{})}})
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(10*time.Millisecond, cancel)

		res := collect(ctx, fake, Request{})

		if len(res.events) != 1 || KindOf(res.err) != KindCanceled {
			t.Errorf("result = %+v, want one event and a canceled error", res)
		}
	})

	t.Run("deadline while waiting", func(t *testing.T) {
		fake := NewFake([]Step{{Wait: make(chan struct{})}})
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
		defer cancel()

		if res := collect(ctx, fake, Request{}); KindOf(res.err) != KindTimeout {
			t.Errorf("error = %v, want a timeout", res.err)
		}
	})
}

func TestFakeWithoutScript(t *testing.T) {
	res := collect(t.Context(), NewFake(), Request{})
	if res.err == nil {
		t.Error("error = nil, want an error when the fake has no script")
	}
}
