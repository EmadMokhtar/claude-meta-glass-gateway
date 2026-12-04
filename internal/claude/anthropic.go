package claude

import (
	"context"
	"errors"
	"iter"
	"net/http"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Effort is the output_config.effort value of every call.
//
// The plan asks for no extended thinking, so that the first spoken word
// comes fast. Current models such as claude-sonnet-5-5 reject
// thinking {"type": "disabled"}. At effort "low" they skip thinking on most
// simple requests. The setting works on claude-sonnet-5-5, claude-haiku-5-5
// and other models from Claude 4.6 on; Claude Haiku 4.5 and Sonnet 4.5
// reject it. See docs/adr/0008-low-effort-instead-of-disabled-thinking.md.
const Effort = anthropic.OutputConfigEffortLow

// Anthropic is the Client for the real Claude API.
type Anthropic struct {
	client    anthropic.Client
	model     string
	maxTokens int64
}

// NewAnthropic returns a client that uses apiKey, model and maxTokens for
// every call. opts are extra SDK options; tests use them to point the
// client at a local server.
//
// Because the key is passed explicitly, the SDK does not look for other
// credentials in the environment.
func NewAnthropic(apiKey, model string, maxTokens int64, opts ...option.RequestOption) *Anthropic {
	opts = append([]option.RequestOption{option.WithAPIKey(apiKey)}, opts...)
	return &Anthropic{
		client:    anthropic.NewClient(opts...),
		model:     model,
		maxTokens: maxTokens,
	}
}

// Stream implements Client.
func (a *Anthropic) Stream(ctx context.Context, req Request) iter.Seq2[Event, error] {
	return func(yield func(Event, error) bool) {
		stream := a.client.Messages.NewStreaming(ctx, a.params(req))
		// Close ends the HTTP response, also when the caller stops early.
		defer func() { _ = stream.Close() }()

		var usage Usage
		for stream.Next() {
			ev, ok := convert(stream.Current(), &usage)
			if !ok {
				continue
			}
			if !yield(ev, nil) {
				return
			}
		}
		if err := stream.Err(); err != nil {
			yield(Event{}, classify(ctx, err))
		}
	}
}

func (a *Anthropic) params(req Request) anthropic.MessageNewParams {
	messages := make([]anthropic.MessageParam, 0, len(req.Messages))
	for _, m := range req.Messages {
		block := anthropic.NewTextBlock(m.Text)
		if m.Role == RoleAssistant {
			messages = append(messages, anthropic.NewAssistantMessage(block))
		} else {
			messages = append(messages, anthropic.NewUserMessage(block))
		}
	}

	params := anthropic.MessageNewParams{
		Model:        a.model,
		MaxTokens:    a.maxTokens,
		Messages:     messages,
		OutputConfig: anthropic.OutputConfigParam{Effort: Effort},
	}
	if req.System != "" {
		params.System = []anthropic.TextBlockParam{{Text: req.System}}
	}
	return params
}

// convert turns one SDK stream event into an Event. It returns false for
// events that the gateway does not pass on: thinking blocks, pings, block
// start and stop, and event types the API adds later.
//
// The input token count arrives in message_start and the output token count
// in message_delta, so usage collects them across events.
func convert(e anthropic.MessageStreamEventUnion, usage *Usage) (Event, bool) {
	switch ev := e.AsAny().(type) {
	case anthropic.MessageStartEvent:
		u := ev.Message.Usage
		usage.InputTokens = u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens
	case anthropic.ContentBlockDeltaEvent:
		if d, ok := ev.Delta.AsAny().(anthropic.TextDelta); ok && d.Text != "" {
			return Event{Type: EventText, Text: d.Text}, true
		}
	case anthropic.MessageDeltaEvent:
		usage.OutputTokens = ev.Usage.OutputTokens
		return Event{Type: EventStop, StopReason: string(ev.Delta.StopReason), Usage: *usage}, true
	}
	return Event{}, false
}

// classify wraps err in an *Error with the right kind.
//
// An error event inside a stream has the HTTP status of the stream, 200,
// so the error type from the body decides first and the status second.
func classify(ctx context.Context, err error) error {
	kind := KindUpstream
	var apiErr *anthropic.Error
	switch {
	case errors.As(err, &apiErr):
		switch {
		case apiErr.Type() == anthropic.ErrorTypeOverloadedError,
			apiErr.Type() == anthropic.ErrorTypeRateLimitError,
			apiErr.StatusCode == 529,
			apiErr.StatusCode == http.StatusTooManyRequests:
			kind = KindOverloaded
		case apiErr.Type() == anthropic.ErrorTypeTimeoutError:
			kind = KindTimeout
		}
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded):
		kind = KindTimeout
	case errors.Is(err, context.Canceled) || ctx.Err() != nil:
		kind = KindCanceled
	}
	return &Error{Kind: kind, Err: err}
}
