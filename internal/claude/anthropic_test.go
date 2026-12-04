package claude

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// fakeAPI is an httptest server that stands in for the Claude API. It
// answers every request with a fixed status and body, and keeps the request
// bodies it received.
type fakeAPI struct {
	*httptest.Server
	mu     sync.Mutex
	bodies [][]byte
}

func newFakeAPI(t *testing.T, status int, contentType, body string) *fakeAPI {
	t.Helper()
	api := &fakeAPI{}
	api.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		api.mu.Lock()
		api.bodies = append(api.bodies, b)
		api.mu.Unlock()
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(api.Close)
	return api
}

func (a *fakeAPI) requestBodies() [][]byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.bodies
}

func recording(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		t.Fatalf("read recording: %v", err)
	}
	return string(b)
}

func newTestClient(baseURL string) *Anthropic {
	return NewAnthropic("sk-ant-test", "claude-sonnet-5-5", 400,
		option.WithBaseURL(baseURL),
		option.WithMaxRetries(0),
	)
}

type streamResult struct {
	events []Event
	err    error
}

func collect(ctx context.Context, c Client, req Request) streamResult {
	var res streamResult
	for ev, err := range c.Stream(ctx, req) {
		if err != nil {
			res.err = err
			break
		}
		res.events = append(res.events, ev)
	}
	return res
}

var testRequest = Request{
	System: "You are a voice assistant.",
	Messages: []Message{
		{Role: RoleUser, Text: "Hi"},
		{Role: RoleAssistant, Text: "Hello."},
		{Role: RoleUser, Text: "How are you?"},
	},
}

func TestAnthropicStreamRecordings(t *testing.T) {
	tests := []struct {
		name       string
		recording  string
		wantEvents []Event
		wantKind   ErrorKind // checked only when wantErr is true
		wantErr    bool
	}{
		{
			name:      "text only",
			recording: "text_only.sse",
			wantEvents: []Event{
				{Type: EventText, Text: "Hello"},
				{Type: EventText, Text: " there, friend."},
				{Type: EventStop, StopReason: StopEndTurn, Usage: Usage{InputTokens: 25, OutputTokens: 6}},
			},
		},
		{
			name:      "thinking and unknown events are not passed on",
			recording: "thinking_then_text.sse",
			wantEvents: []Event{
				{Type: EventText, Text: "Four."},
				{Type: EventStop, StopReason: StopMaxTokens, Usage: Usage{InputTokens: 40, OutputTokens: 400}},
			},
		},
		{
			name:       "error in the middle of the stream",
			recording:  "error_mid_stream.sse",
			wantEvents: []Event{{Type: EventText, Text: "The label says"}},
			wantErr:    true,
			wantKind:   KindOverloaded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := newFakeAPI(t, http.StatusOK, "text/event-stream", recording(t, tt.recording))

			res := collect(t.Context(), newTestClient(api.URL), testRequest)

			if !reflect.DeepEqual(res.events, tt.wantEvents) {
				t.Errorf("events =\n%+v\nwant\n%+v", res.events, tt.wantEvents)
			}
			if !tt.wantErr {
				if res.err != nil {
					t.Fatalf("error = %v, want none", res.err)
				}
				return
			}
			if res.err == nil {
				t.Fatal("error = nil, want an error")
			}
			if got := KindOf(res.err); got != tt.wantKind {
				t.Errorf("KindOf(%v) = %v, want %v", res.err, got, tt.wantKind)
			}
		})
	}
}

func TestAnthropicRequestBody(t *testing.T) {
	api := newFakeAPI(t, http.StatusOK, "text/event-stream", recording(t, "text_only.sse"))

	if res := collect(t.Context(), newTestClient(api.URL), testRequest); res.err != nil {
		t.Fatalf("stream error = %v", res.err)
	}

	bodies := api.requestBodies()
	if len(bodies) != 1 {
		t.Fatalf("got %d requests, want 1", len(bodies))
	}
	var body struct {
		Model     string `json:"model"`
		MaxTokens int64  `json:"max_tokens"`
		Stream    bool   `json:"stream"`
		System    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"system"`
		Messages []struct {
			Role    string `json:"role"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"messages"`
		OutputConfig struct {
			Effort string `json:"effort"`
		} `json:"output_config"`
		Thinking json.RawMessage `json:"thinking"`
		Tools    json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(bodies[0], &body); err != nil {
		t.Fatalf("decode request body: %v\n%s", err, bodies[0])
	}

	if body.Model != "claude-sonnet-5-5" || body.MaxTokens != 400 || !body.Stream {
		t.Errorf("model, max_tokens, stream = %q, %d, %v", body.Model, body.MaxTokens, body.Stream)
	}
	if len(body.System) != 1 || body.System[0].Text != testRequest.System {
		t.Errorf("system = %+v, want one text block with the prompt", body.System)
	}
	if body.OutputConfig.Effort != "low" {
		t.Errorf("output_config.effort = %q, want low", body.OutputConfig.Effort)
	}
	if body.Thinking != nil {
		t.Errorf("thinking = %s, want the field left out", body.Thinking)
	}
	if body.Tools != nil {
		t.Errorf("tools = %s, want no tools in Milestone 1", body.Tools)
	}
	if len(body.Messages) != len(testRequest.Messages) {
		t.Fatalf("got %d messages, want %d", len(body.Messages), len(testRequest.Messages))
	}
	for i, m := range body.Messages {
		want := testRequest.Messages[i]
		if m.Role != string(want.Role) || len(m.Content) != 1 || m.Content[0].Type != "text" || m.Content[0].Text != want.Text {
			t.Errorf("message %d = %+v, want %+v", i, m, want)
		}
	}
}

func TestAnthropicHTTPErrors(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		wantKind ErrorKind
	}{
		{name: "overloaded", status: 529, body: `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`, wantKind: KindOverloaded},
		{name: "rate limit", status: http.StatusTooManyRequests, body: `{"type":"error","error":{"type":"rate_limit_error","message":"Slow down"}}`, wantKind: KindOverloaded},
		{name: "bad API key", status: http.StatusUnauthorized, body: `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`, wantKind: KindUpstream},
		{name: "server error", status: http.StatusInternalServerError, body: `{"type":"error","error":{"type":"api_error","message":"Internal"}}`, wantKind: KindUpstream},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := newFakeAPI(t, tt.status, "application/json", tt.body)

			res := collect(t.Context(), newTestClient(api.URL), testRequest)

			if len(res.events) != 0 {
				t.Errorf("events = %+v, want none", res.events)
			}
			if got := KindOf(res.err); res.err == nil || got != tt.wantKind {
				t.Errorf("error = %v with kind %v, want kind %v", res.err, got, tt.wantKind)
			}
		})
	}
}

func TestAnthropicContextErrors(t *testing.T) {
	// The server sends the first event and then waits, like a slow answer.
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Hi\"}}\n\n")
		_ = http.NewResponseController(w).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(release); srv.Close() })

	t.Run("cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var res streamResult
		for ev, err := range newTestClient(srv.URL).Stream(ctx, testRequest) {
			if err != nil {
				res.err = err
				break
			}
			res.events = append(res.events, ev)
			cancel() // The app closed the connection after the first piece.
		}
		if len(res.events) != 1 {
			t.Errorf("got %d events, want 1", len(res.events))
		}
		if got := KindOf(res.err); got != KindCanceled {
			t.Errorf("error = %v with kind %v, want canceled", res.err, got)
		}
	})

	t.Run("deadline", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		res := collect(ctx, newTestClient(srv.URL), testRequest)
		if got := KindOf(res.err); got != KindTimeout {
			t.Errorf("error = %v with kind %v, want timeout", res.err, got)
		}
	})

	t.Run("caller stops early", func(t *testing.T) {
		done := make(chan struct{})
		go func() {
			defer close(done)
			for _, err := range newTestClient(srv.URL).Stream(t.Context(), testRequest) {
				if err != nil {
					t.Errorf("first element is an error: %v", err)
				}
				break // The caller stops after the first event.
			}
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("the stream did not end after the caller stopped the loop")
		}
	})
}

func TestKindOf(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want ErrorKind
	}{
		{name: "claude error", err: &Error{Kind: KindOverloaded, Err: errors.New("x")}, want: KindOverloaded},
		{name: "wrapped claude error", err: errors.Join(errors.New("a"), &Error{Kind: KindTimeout, Err: errors.New("x")}), want: KindTimeout},
		{name: "deadline", err: context.DeadlineExceeded, want: KindTimeout},
		{name: "canceled", err: context.Canceled, want: KindCanceled},
		{name: "other", err: errors.New("boom"), want: KindUpstream},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := KindOf(tt.err); got != tt.want {
				t.Errorf("KindOf() = %v, want %v", got, tt.want)
			}
		})
	}
}
