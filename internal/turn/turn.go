// Package turn runs one conversation turn: it reads the session history,
// calls Claude, sends the answer to the app as SSE events and saves the
// turn in the history.
//
// The events and their data are the contract with the app; they are
// described in api/openapi.yaml.
package turn

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"

	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/claude"
	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/session"
)

// SSE event names.
const (
	EventTurn  = "turn"
	EventDelta = "delta"
	EventDone  = "done"
	EventError = "error"
)

// Error codes of the "error" event. The HTTP layer has the codes for
// errors that happen before the stream starts.
const (
	CodeUpstreamOverloaded = "upstream_overloaded"
	CodeUpstreamError      = "upstream_error"
	CodeTimeout            = "timeout"
)

// StartData is the data of the "turn" event, the first event of every stream.
type StartData struct {
	TurnID string `json:"turn_id"`
}

// DeltaData is the data of a "delta" event: one piece of the answer.
type DeltaData struct {
	Text string `json:"text"`
}

// DoneData is the data of the "done" event.
type DoneData struct {
	StopReason string     `json:"stop_reason"`
	Usage      UsageData  `json:"usage"`
	TimingMS   TimingData `json:"timing_ms"`
}

// UsageData counts the tokens of the turn.
type UsageData struct {
	InputTokens  int64 `json:"input_tokens"`
	OutputTokens int64 `json:"output_tokens"`
}

// TimingData holds durations in milliseconds, measured from the start of
// the call to Claude. FirstToken is left out when no text arrived.
type TimingData struct {
	FirstToken *int64 `json:"first_token,omitempty"`
	Total      int64  `json:"total"`
}

// ErrorData is the data of the "error" event.
type ErrorData struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Emitter sends one SSE event to the app. *sse.Writer implements it.
type Emitter interface {
	Event(name string, data any) error
}

// Service starts turns. It is safe for concurrent use.
type Service struct {
	client  claude.Client
	store   *session.Store
	system  string
	timeout time.Duration
}

// NewService returns a Service. system is the system prompt. timeout limits
// one call to Claude.
func NewService(client claude.Client, store *session.Store, system string, timeout time.Duration) *Service {
	return &Service{client: client, store: store, system: system, timeout: timeout}
}

// Begin reserves the session for a new turn. It returns an error that
// matches session.ErrBusy when a turn of this session is already running.
// Call Begin before the SSE stream starts, so that the HTTP layer can still
// answer 409.
func (s *Service) Begin(sessionID string) (*Turn, error) {
	st, err := s.store.Begin(sessionID)
	if err != nil {
		return nil, err
	}
	return &Turn{svc: s, session: st, ID: "turn_" + rand.Text()}, nil
}

// Turn is one reserved turn. Call Run exactly once.
type Turn struct {
	svc     *Service
	session *session.Turn
	// ID is sent to the app in the "turn" event.
	ID string
}

// Abort releases the session without saving anything. Use it when the SSE
// stream cannot start, and defer it as a guard against panics. After Run
// has ended the turn, Abort does nothing. Do not call Run after Abort.
func (t *Turn) Abort() {
	t.session.Abort()
}

// Outcome is how a turn ended.
type Outcome string

// The outcomes.
const (
	// OutcomeDone: Claude finished, and the app got the "done" event.
	OutcomeDone Outcome = "done"
	// OutcomeError: the call failed, and the app got the "error" event.
	OutcomeError Outcome = "error"
	// OutcomeInterrupted: the app closed the connection (barge-in).
	OutcomeInterrupted Outcome = "interrupted"
)

// Result describes a finished turn for the log.
type Result struct {
	TurnID     string
	Outcome    Outcome
	StopReason string // set when Outcome is OutcomeDone
	ErrorCode  string // set when Outcome is OutcomeError
	Err        error  // the cause of an error or an interruption
	Usage      claude.Usage
	FirstToken time.Duration // zero when no text arrived
	Total      time.Duration
	// Saved tells whether the turn was added to the session history.
	Saved bool
}

// Run sends the user's text with the history to Claude and streams the
// answer to out: first a "turn" event, then "delta" events, then "done" or
// "error".
//
// ctx is the request context. When it ends, the app has closed the
// connection: Run stops the call to Claude and saves the text that the app
// already received as the assistant message, so that Claude later knows
// what the user heard.
//
// The session is released before the last event is sent, so the app can
// start the next turn as soon as it reads "done" or "error".
func (t *Turn) Run(ctx context.Context, text string, out Emitter) Result {
	start := time.Now()
	res := Result{TurnID: t.ID}

	if err := out.Event(EventTurn, StartData{TurnID: t.ID}); err != nil {
		t.session.Abort()
		res.Outcome, res.Err, res.Total = OutcomeInterrupted, err, time.Since(start)
		return res
	}

	callCtx, cancel := context.WithTimeout(ctx, t.svc.timeout)
	defer cancel()
	userMsg := claude.Message{Role: claude.RoleUser, Text: text}
	req := claude.Request{
		System:   t.svc.system,
		Messages: append(t.session.History(), userMsg),
	}

	var (
		sent      strings.Builder // the text the app has received
		stop      *claude.Event
		streamErr error
		writeErr  error
	)
stream:
	for ev, err := range t.svc.client.Stream(callCtx, req) {
		if err != nil {
			streamErr = err
			break
		}
		switch ev.Type {
		case claude.EventText:
			if res.FirstToken == 0 {
				res.FirstToken = time.Since(start)
			}
			if writeErr = out.Event(EventDelta, DeltaData{Text: ev.Text}); writeErr != nil {
				// The app is gone. Leaving the loop stops the call to Claude.
				break stream
			}
			sent.WriteString(ev.Text)
		case claude.EventStop:
			stop = &ev
		}
	}
	res.Total = time.Since(start)
	answer := claude.Message{Role: claude.RoleAssistant, Text: sent.String()}

	switch {
	case writeErr == nil && streamErr == nil && stop != nil:
		res.Outcome, res.StopReason, res.Usage = OutcomeDone, stop.StopReason, stop.Usage
		// A refused turn is not saved, so it does not affect the next turns.
		// An empty answer cannot be saved: the API rejects empty text.
		if stop.StopReason != claude.StopRefusal && strings.TrimSpace(answer.Text) != "" {
			t.session.Commit(userMsg, answer)
			res.Saved = true
		} else {
			t.session.Abort()
		}
		_ = out.Event(EventDone, doneData(res))

	case writeErr != nil || ctx.Err() != nil:
		res.Outcome = OutcomeInterrupted
		// The first cause is enough: the others follow from it.
		res.Err = cmp.Or(writeErr, streamErr, context.Cause(ctx))
		if strings.TrimSpace(answer.Text) != "" {
			t.session.Commit(userMsg, answer)
			res.Saved = true
		} else {
			t.session.Abort()
		}

	default:
		// The plan removes a failed turn, so the history stays valid.
		t.session.Abort()
		if streamErr == nil {
			streamErr = errors.New("the stream from Claude ended without a stop event")
		}
		code, message := errorCode(streamErr)
		res.Outcome, res.ErrorCode, res.Err = OutcomeError, code, streamErr
		_ = out.Event(EventError, ErrorData{Code: code, Message: message})
	}
	return res
}

func doneData(res Result) DoneData {
	d := DoneData{
		StopReason: res.StopReason,
		Usage:      UsageData{InputTokens: res.Usage.InputTokens, OutputTokens: res.Usage.OutputTokens},
		TimingMS:   TimingData{Total: res.Total.Milliseconds()},
	}
	if res.FirstToken > 0 {
		ms := res.FirstToken.Milliseconds()
		d.TimingMS.FirstToken = &ms
	}
	return d
}

// errorCode maps a failed call to the code and message of the "error"
// event. The message is for people who read logs; the app speaks a
// sentence of its own for each code. It never contains upstream details.
func errorCode(err error) (code, message string) {
	switch claude.KindOf(err) {
	case claude.KindOverloaded:
		return CodeUpstreamOverloaded, "Claude is busy. Try again in a moment."
	case claude.KindTimeout:
		return CodeTimeout, "Claude took too long to answer."
	default:
		return CodeUpstreamError, "The call to Claude failed."
	}
}
