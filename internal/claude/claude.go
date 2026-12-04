// Package claude is the gateway's small view of the Claude API.
//
// The rest of the gateway uses only the types in this file: the Client
// interface, Request, Message and Event. Anthropic implements Client with
// the Anthropic Go SDK. Fake implements it for tests and replays a fixed
// list of events.
package claude

import (
	"context"
	"errors"
	"fmt"
	"iter"
)

// Role is the author of a message in the conversation.
type Role string

// The two roles of the Messages API.
const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message is one text message of the conversation history.
// Milestone 5 adds images and Milestone 6 adds tool blocks.
type Message struct {
	Role Role
	Text string
}

// Request is one call to Claude. The model and the token limit are part of
// the client's configuration, not of the request.
type Request struct {
	System   string
	Messages []Message
}

// EventType tells which fields of an Event are set.
type EventType int

// The event types. Stream events of other kinds, such as thinking blocks or
// event types that the API adds later, are not passed on.
const (
	// EventText is a piece of the answer. Text is set.
	EventText EventType = iota + 1
	// EventStop ends the answer. StopReason and Usage are set.
	EventStop
)

// Stop reasons that the gateway handles. Claude can send others; they are
// passed on unchanged.
const (
	StopEndTurn   = "end_turn"
	StopMaxTokens = "max_tokens"
	StopRefusal   = "refusal"
)

// Event is one item of Claude's streamed answer.
type Event struct {
	Type       EventType
	Text       string
	StopReason string
	Usage      Usage
}

// Usage counts the tokens of one call.
type Usage struct {
	InputTokens  int64
	OutputTokens int64
}

// Client sends one request to Claude and streams the answer.
//
// The returned sequence yields events in order. When the call fails, the
// last element has a non-nil error, which is a *Error. Cancelling ctx stops
// the call; the sequence then ends with an error. A caller may stop the
// loop early; the client then closes the connection to Claude.
type Client interface {
	Stream(ctx context.Context, req Request) iter.Seq2[Event, error]
}

// ErrorKind sorts failures into the groups the app must tell apart.
type ErrorKind int

// The kinds of failure.
const (
	// KindUpstream is every failure that has no more specific kind.
	KindUpstream ErrorKind = iota
	// KindOverloaded means Claude is overloaded or the account hit a rate
	// limit. A later retry can work.
	KindOverloaded
	// KindTimeout means the call took longer than its time limit.
	KindTimeout
	// KindCanceled means the caller cancelled the call, for example because
	// the app closed the connection.
	KindCanceled
)

func (k ErrorKind) String() string {
	switch k {
	case KindOverloaded:
		return "overloaded"
	case KindTimeout:
		return "timeout"
	case KindCanceled:
		return "canceled"
	default:
		return "upstream"
	}
}

// Error is a failed call to Claude, with its kind.
type Error struct {
	Kind ErrorKind
	Err  error
}

func (e *Error) Error() string { return fmt.Sprintf("claude %s: %v", e.Kind, e.Err) }

func (e *Error) Unwrap() error { return e.Err }

// KindOf returns the kind of err. Errors that are not an *Error count as
// KindUpstream, except the two context errors.
func KindOf(err error) ErrorKind {
	var cerr *Error
	switch {
	case errors.As(err, &cerr):
		return cerr.Kind
	case errors.Is(err, context.DeadlineExceeded):
		return KindTimeout
	case errors.Is(err, context.Canceled):
		return KindCanceled
	default:
		return KindUpstream
	}
}
