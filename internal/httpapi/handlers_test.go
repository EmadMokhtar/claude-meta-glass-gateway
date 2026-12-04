package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"iter"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/claude"
	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/session"
	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/turn"
)

// syncBuffer is a bytes.Buffer that is safe for the server goroutines and
// the test to use at the same time.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type harness struct {
	fake    *claude.Fake
	store   *session.Store
	handler http.Handler
	logs    *syncBuffer
}

// newHarness builds the router with a fake Claude client. change can
// adjust the options before the router is built.
func newHarness(t *testing.T, fake *claude.Fake, change func(*Options)) *harness {
	t.Helper()
	h := &harness{fake: fake, store: session.NewStore(time.Hour, 40), logs: &syncBuffer{}}
	opts := Options{
		Logger:       slog.New(slog.NewJSONHandler(h.logs, nil)),
		GatewayToken: testToken,
		MaxBodyBytes: 1 << 20,
		Model:        "claude-test",
		Turns:        turn.NewService(fake, h.store, "system prompt", time.Minute),
		Sessions:     h.store,
	}
	if change != nil {
		change(&opts)
	}
	h.handler = NewRouter(opts)
	return h
}

func newTurnRequest(ctx context.Context, body string) *http.Request {
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/turns", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	return req
}

func (h *harness) postTurn(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, newTurnRequest(t.Context(), body))
	return rec
}

func turnBody(sessionID, text string) string {
	b, _ := json.Marshal(map[string]string{"session_id": sessionID, "text": text, "locale": "en-US"})
	return string(b)
}

type sseEvent struct {
	Name string
	Data string
}

// parseSSE splits an SSE body into events. It skips comment lines.
func parseSSE(t *testing.T, body string) []sseEvent {
	t.Helper()
	var events []sseEvent
	for _, block := range strings.Split(body, "\n\n") {
		var ev sseEvent
		for _, line := range strings.Split(block, "\n") {
			switch {
			case line == "" || strings.HasPrefix(line, ":"):
			case strings.HasPrefix(line, "event: "):
				ev.Name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				ev.Data = strings.TrimPrefix(line, "data: ")
			default:
				t.Errorf("unexpected SSE line %q", line)
			}
		}
		if ev.Name != "" {
			events = append(events, ev)
		}
	}
	return events
}

func TestPostTurnStreamsTheAnswer(t *testing.T) {
	h := newHarness(t, claude.NewFake(claude.TextAnswer("Hello", " to you, my friend.")), nil)

	rec := h.postTurn(t, turnBody("test-1", "Say hello in five words."))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type = %q", got)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Error("no X-Request-ID header")
	}

	events := parseSSE(t, rec.Body.String())
	var names []string
	for _, ev := range events {
		names = append(names, ev.Name)
	}
	if want := []string{"turn", "delta", "delta", "done"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("events = %v, want %v\n%s", names, want, rec.Body)
	}
	if !strings.HasPrefix(events[0].Data, `{"turn_id":"turn_`) {
		t.Errorf("turn data = %s", events[0].Data)
	}
	if events[1].Data != `{"text":"Hello"}` || events[2].Data != `{"text":" to you, my friend."}` {
		t.Errorf("delta data = %s, %s", events[1].Data, events[2].Data)
	}
	var done struct {
		StopReason string `json:"stop_reason"`
		Usage      struct {
			InputTokens  int64 `json:"input_tokens"`
			OutputTokens int64 `json:"output_tokens"`
		} `json:"usage"`
		TimingMS map[string]int64 `json:"timing_ms"`
	}
	if err := json.Unmarshal([]byte(events[3].Data), &done); err != nil {
		t.Fatalf("decode done: %v", err)
	}
	if done.StopReason != "end_turn" || done.Usage.OutputTokens != 2 {
		t.Errorf("done = %+v", done)
	}
	if _, ok := done.TimingMS["total"]; !ok {
		t.Errorf("timing_ms = %v, want a total", done.TimingMS)
	}
}

func TestPostTurnRemembersTheSession(t *testing.T) {
	h := newHarness(t, claude.NewFake(claude.TextAnswer("Hi, Lina."), claude.TextAnswer("Lina.")), nil)

	h.postTurn(t, turnBody("test-1", "My name is Lina."))
	h.postTurn(t, turnBody("test-1", "What is my name?"))
	h.postTurn(t, turnBody("other", "What is my name?"))

	reqs := h.fake.Requests()
	if len(reqs) != 3 {
		t.Fatalf("got %d calls to Claude, want 3", len(reqs))
	}
	wantSecond := []claude.Message{
		{Role: claude.RoleUser, Text: "My name is Lina."},
		{Role: claude.RoleAssistant, Text: "Hi, Lina."},
		{Role: claude.RoleUser, Text: "What is my name?"},
	}
	if !reflect.DeepEqual(reqs[1].Messages, wantSecond) {
		t.Errorf("second call messages = %+v", reqs[1].Messages)
	}
	if len(reqs[2].Messages) != 1 {
		t.Errorf("another session sent %d messages, want only its own 1", len(reqs[2].Messages))
	}
}

func TestPostTurnRejects(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		token      string
		maxBody    int64
		wantStatus int
		wantCode   string
	}{
		{name: "wrong token", body: turnBody("s", "hi"), token: "wrong", wantStatus: 401, wantCode: codeUnauthorized},
		{name: "not JSON", body: "hello", wantStatus: 400, wantCode: codeBadRequest},
		{name: "JSON array", body: `["hello"]`, wantStatus: 400, wantCode: codeBadRequest},
		{name: "two JSON objects", body: turnBody("s", "hi") + turnBody("s", "hi"), wantStatus: 400, wantCode: codeBadRequest},
		{name: "missing session ID", body: `{"text":"hi"}`, wantStatus: 400, wantCode: codeBadRequest},
		{name: "session ID with a space", body: turnBody("a b", "hi"), wantStatus: 400, wantCode: codeBadRequest},
		{name: "session ID too long", body: turnBody(strings.Repeat("a", 129), "hi"), wantStatus: 400, wantCode: codeBadRequest},
		{name: "missing text", body: `{"session_id":"s"}`, wantStatus: 400, wantCode: codeBadRequest},
		{name: "text of spaces", body: turnBody("s", "   \n "), wantStatus: 400, wantCode: codeBadRequest},
		{name: "text is a number", body: `{"session_id":"s","text":42}`, wantStatus: 400, wantCode: codeBadRequest},
		{
			name:       "image before Milestone 5",
			body:       `{"session_id":"s","text":"What is this?","image":{"media_type":"image/jpeg","data":"AAAA"}}`,
			wantStatus: 400, wantCode: codeBadRequest,
		},
		{name: "body over the limit", body: turnBody("s", strings.Repeat("a", 200)), maxBody: 100, wantStatus: 413, wantCode: codePayloadTooLarge},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, claude.NewFake(claude.TextAnswer("x")), func(o *Options) {
				if tt.maxBody > 0 {
					o.MaxBodyBytes = tt.maxBody
				}
			})
			req := newTurnRequest(t.Context(), tt.body)
			if tt.token != "" {
				req.Header.Set("Authorization", "Bearer "+tt.token)
			}
			rec := httptest.NewRecorder()

			h.handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tt.wantStatus, rec.Body)
			}
			if body := decodeError(t, rec); body.Code != tt.wantCode || body.Message == "" {
				t.Errorf("error body = %+v, want code %q and a message", body, tt.wantCode)
			}
			if n := len(h.fake.Requests()); n != 0 {
				t.Errorf("Claude was called %d times, want 0", n)
			}
		})
	}
}

func TestPostTurnAcceptsOptionalFields(t *testing.T) {
	h := newHarness(t, claude.NewFake(claude.TextAnswer("ok")), nil)

	rec := h.postTurn(t, `{"session_id":"0b6f7c1e-2a4d-4c59-9d0e-5a1f0e3b7c11","text":"hi","locale":"ar-EG",`+
		`"capabilities":["capture_photo"],"image":null,"field_from_a_newer_app":true}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
}

// startServer runs the router on a real HTTP server, for tests that need
// a real connection.
func startServer(t *testing.T, h *harness) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h.handler)
	t.Cleanup(srv.Close)
	return srv
}

// clientTurnRequest builds a POST /v1/turns request for a real HTTP client.
func clientTurnRequest(ctx context.Context, baseURL, body string) *http.Request {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/turns", strings.NewReader(body))
	if err != nil {
		panic(err) // Only a bad method or URL fails, and both are fixed here.
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	return req
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestPostTurnSessionBusy(t *testing.T) {
	release := make(chan struct{})
	h := newHarness(t, claude.NewFake([]claude.Step{{Wait: release}, {Event: claude.Event{Type: claude.EventStop, StopReason: "end_turn"}}}), nil)
	srv := startServer(t, h)

	first := make(chan error, 1)
	go func() {
		resp, err := srv.Client().Do(clientTurnRequest(t.Context(), srv.URL, turnBody("test-1", "first")))
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
		first <- err
	}()
	waitFor(t, "the first turn to call Claude", func() bool { return len(h.fake.Requests()) == 1 })

	rec := h.postTurn(t, turnBody("test-1", "second"))

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body %s", rec.Code, rec.Body)
	}
	if body := decodeError(t, rec); body.Code != codeSessionBusy {
		t.Errorf("code = %q, want %q", body.Code, codeSessionBusy)
	}
	close(release)
	if err := <-first; err != nil {
		t.Errorf("first request: %v", err)
	}
}

// TestClientDisconnectCancelsClaude closes the connection after the first
// piece of the answer, like a barge-in. The call to Claude must end, and
// the piece the app received must be saved.
func TestClientDisconnectCancelsClaude(t *testing.T) {
	h := newHarness(t, claude.NewFake([]claude.Step{
		{Event: claude.Event{Type: claude.EventText, Text: "It is a"}},
		{Wait: make(chan struct{})}, // Claude would keep going for ever.
	}), nil)
	srv := startServer(t, h)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	resp, err := srv.Client().Do(clientTurnRequest(ctx, srv.URL, turnBody("test-1", "What is this?")))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	reader := bufio.NewReader(resp.Body)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read stream: %v", err)
		}
		if strings.HasPrefix(line, "event: delta") {
			break
		}
	}

	cancel() // The app closes the connection.

	// When the turn has ended, the session is free again.
	var history []claude.Message
	waitFor(t, "the turn to end after the disconnect", func() bool {
		tr, err := h.store.Begin("test-1")
		if err != nil {
			return false
		}
		history = tr.History()
		tr.Abort()
		return true
	})
	want := []claude.Message{{Role: claude.RoleUser, Text: "What is this?"}, {Role: claude.RoleAssistant, Text: "It is a"}}
	if !reflect.DeepEqual(history, want) {
		t.Errorf("history = %+v, want %+v", history, want)
	}
	waitFor(t, "the turn log line", func() bool { return strings.Contains(h.logs.String(), `"outcome":"interrupted"`) })
}

func TestPostTurnSendsKeepAlive(t *testing.T) {
	release := make(chan struct{})
	time.AfterFunc(50*time.Millisecond, func() { close(release) })
	h := newHarness(t, claude.NewFake([]claude.Step{{Wait: release}, {Event: claude.Event{Type: claude.EventStop, StopReason: "end_turn"}}}),
		func(o *Options) { o.KeepAlive = 5 * time.Millisecond })

	rec := h.postTurn(t, turnBody("test-1", "Think slowly."))

	if !strings.Contains(rec.Body.String(), ": keep-alive\n\n") {
		t.Errorf("body has no keep-alive comment:\n%s", rec.Body)
	}
}

func TestTurnLog(t *testing.T) {
	const secretText = "my secret question"
	tests := []struct {
		name       string
		logContent bool
	}{
		{name: "content not logged by default", logContent: false},
		{name: "content logged when LOG_CONTENT is true", logContent: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, claude.NewFake(claude.TextAnswer("Answer.")), func(o *Options) { o.LogContent = tt.logContent })

			h.postTurn(t, turnBody("test-1", secretText))

			var line map[string]any
			for _, l := range strings.Split(strings.TrimSpace(h.logs.String()), "\n") {
				var m map[string]any
				if err := json.Unmarshal([]byte(l), &m); err == nil && m["msg"] == "turn" {
					line = m
				}
			}
			if line == nil {
				t.Fatalf("no turn log line in:\n%s", h.logs)
			}
			for _, key := range []string{"request_id", "session_id", "turn_id", "model", "outcome", "stop_reason", "input_tokens", "output_tokens", "first_token_ms", "total_ms"} {
				if _, ok := line[key]; !ok {
					t.Errorf("turn log has no %s: %v", key, line)
				}
			}
			if line["session_id"] != "test-1" || line["model"] != "claude-test" || line["outcome"] != "done" {
				t.Errorf("turn log = %v", line)
			}
			if got := strings.Contains(h.logs.String(), secretText); got != tt.logContent {
				t.Errorf("log contains the user's text: %v, want %v", got, tt.logContent)
			}
			if strings.Contains(h.logs.String(), testToken) {
				t.Error("the log contains the gateway token")
			}
		})
	}
}

func TestDeleteSession(t *testing.T) {
	h := newHarness(t, claude.NewFake(claude.TextAnswer("Hi, Lina.")), nil)
	h.postTurn(t, turnBody("test-1", "My name is Lina."))

	tests := []struct {
		name       string
		path       string
		token      string
		wantStatus int
	}{
		{name: "wrong token", path: "/v1/sessions/test-1", token: "wrong", wantStatus: http.StatusUnauthorized},
		{name: "invalid session ID", path: "/v1/sessions/a%20b", token: testToken, wantStatus: http.StatusBadRequest},
		{name: "existing session", path: "/v1/sessions/test-1", token: testToken, wantStatus: http.StatusNoContent},
		{name: "unknown session", path: "/v1/sessions/never-existed", token: testToken, wantStatus: http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, tt.path, nil)
			req.Header.Set("Authorization", "Bearer "+tt.token)
			rec := httptest.NewRecorder()

			h.handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d; body %s", rec.Code, tt.wantStatus, rec.Body)
			}
		})
	}

	h.postTurn(t, turnBody("test-1", "What is my name?"))
	reqs := h.fake.Requests()
	if got := reqs[len(reqs)-1].Messages; len(got) != 1 {
		t.Errorf("the turn after DELETE sent %d messages, want 1 (no history)", len(got))
	}
}

func TestPostTurnUpstreamErrorEvent(t *testing.T) {
	h := newHarness(t, claude.NewFake(claude.FailAfter(&claude.Error{Kind: claude.KindOverloaded, Err: errors.New("overloaded_error")}, "The")), nil)

	rec := h.postTurn(t, turnBody("test-1", "Read the label."))

	events := parseSSE(t, rec.Body.String())
	last := events[len(events)-1]
	if last.Name != "error" || !strings.Contains(last.Data, `"code":"upstream_overloaded"`) {
		t.Errorf("last event = %+v, want an upstream_overloaded error", last)
	}
	if strings.Contains(last.Data, "overloaded_error") {
		t.Errorf("error event %s contains upstream details", last.Data)
	}
}

// panicClient is a Claude client that panics, like a bug in the SDK.
type panicClient struct{}

func (panicClient) Stream(context.Context, claude.Request) iter.Seq2[claude.Event, error] {
	return func(func(claude.Event, error) bool) { panic("bug in the client") }
}

func TestPanicReleasesTheSession(t *testing.T) {
	h := newHarness(t, claude.NewFake(), nil)
	h.handler = NewRouter(Options{
		Logger:       slog.New(slog.NewJSONHandler(h.logs, nil)),
		GatewayToken: testToken,
		MaxBodyBytes: 1 << 20,
		Turns:        turn.NewService(panicClient{}, h.store, "system prompt", time.Minute),
		Sessions:     h.store,
	})

	func() {
		// net/http recovers a panic in a handler; the recorder does not.
		defer func() { _ = recover() }()
		h.postTurn(t, turnBody("test-1", "hi"))
	}()

	tr, err := h.store.Begin("test-1")
	if err != nil {
		t.Fatalf("Begin() after the panic: error = %v, want the session free", err)
	}
	tr.Abort()
}
