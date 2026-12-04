package sse

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNewWriterSetsHeaders(t *testing.T) {
	rec := httptest.NewRecorder()

	if _, err := NewWriter(rec); err != nil {
		t.Fatalf("NewWriter() error = %v", err)
	}

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
	wantHeaders := map[string]string{
		"Content-Type":      "text/event-stream",
		"Cache-Control":     "no-cache",
		"X-Accel-Buffering": "no",
	}
	for name, want := range wantHeaders {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("header %s = %q, want %q", name, got, want)
		}
	}
	if !rec.Flushed {
		t.Error("headers were not flushed")
	}
}

func TestEvent(t *testing.T) {
	tests := []struct {
		name  string
		event string
		data  any
		want  string
	}{
		{
			name:  "struct data",
			event: "delta",
			data: struct {
				Text string `json:"text"`
			}{Text: "Hello"},
			want: "event: delta\ndata: {\"text\":\"Hello\"}\n\n",
		},
		{
			name:  "newline in the text stays inside one data line",
			event: "delta",
			data:  map[string]string{"text": "line one\nline two"},
			want:  "event: delta\ndata: {\"text\":\"line one\\nline two\"}\n\n",
		},
		{
			name:  "empty object",
			event: "paused",
			data:  struct{}{},
			want:  "event: paused\ndata: {}\n\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			w, err := NewWriter(rec)
			if err != nil {
				t.Fatalf("NewWriter() error = %v", err)
			}
			rec.Flushed = false

			if err := w.Event(tt.event, tt.data); err != nil {
				t.Fatalf("Event() error = %v", err)
			}

			if got := rec.Body.String(); got != tt.want {
				t.Errorf("body = %q, want %q", got, tt.want)
			}
			if !rec.Flushed {
				t.Error("event was not flushed")
			}
		})
	}
}

func TestEventRejectsBadInput(t *testing.T) {
	tests := []struct {
		name  string
		event string
		data  any
	}{
		{name: "newline in the event name", event: "delta\ndata: x", data: struct{}{}},
		{name: "empty event name", event: "", data: struct{}{}},
		{name: "data that is not JSON", event: "delta", data: make(chan int)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			w, err := NewWriter(rec)
			if err != nil {
				t.Fatalf("NewWriter() error = %v", err)
			}

			if err := w.Event(tt.event, tt.data); err == nil {
				t.Error("Event() error = nil, want an error")
			}
			if rec.Body.Len() != 0 {
				t.Errorf("body = %q, want nothing written", rec.Body.String())
			}
		})
	}
}

func TestComment(t *testing.T) {
	rec := httptest.NewRecorder()
	w, err := NewWriter(rec)
	if err != nil {
		t.Fatalf("NewWriter() error = %v", err)
	}

	if err := w.Comment("keep-alive"); err != nil {
		t.Fatalf("Comment() error = %v", err)
	}
	if err := w.Comment("bad\ncomment"); err == nil {
		t.Error("Comment() with a newline: error = nil, want an error")
	}

	if got, want := rec.Body.String(), ": keep-alive\n\n"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestKeepAlive(t *testing.T) {
	rec := httptest.NewRecorder()
	w, err := NewWriter(rec)
	if err != nil {
		t.Fatalf("NewWriter() error = %v", err)
	}

	stop := w.KeepAlive(5 * time.Millisecond)
	time.Sleep(40 * time.Millisecond)
	if err := w.Event("delta", map[string]string{"text": "x"}); err != nil {
		t.Fatalf("Event() error = %v", err)
	}
	stop()
	stop() // A second call must be safe.

	// stop waits for the goroutine, so the body does not change any more.
	body := rec.Body.String()
	time.Sleep(20 * time.Millisecond)
	if rec.Body.String() != body {
		t.Error("the keep-alive goroutine wrote after stop() returned")
	}

	if n := strings.Count(body, ": keep-alive\n\n"); n < 2 {
		t.Errorf("found %d keep-alive lines in %q, want at least 2", n, body)
	}
	if !strings.Contains(body, "event: delta\ndata: {\"text\":\"x\"}\n\n") {
		t.Errorf("event is missing or broken by a keep-alive line: %q", body)
	}
}

// noFlushWriter is an http.ResponseWriter that cannot flush.
type noFlushWriter struct {
	header http.Header
}

func (w *noFlushWriter) Header() http.Header         { return w.header }
func (w *noFlushWriter) Write(b []byte) (int, error) { return len(b), nil }
func (w *noFlushWriter) WriteHeader(int)             {}

func TestNewWriterNeedsFlush(t *testing.T) {
	_, err := NewWriter(&noFlushWriter{header: http.Header{}})
	if !errors.Is(err, http.ErrNotSupported) {
		t.Errorf("NewWriter() error = %v, want http.ErrNotSupported", err)
	}
}

// stuckWriter is a ResponseWriter whose Write blocks until the write
// deadline passes, like a connection to a phone that stopped reading.
// It records every deadline that is set.
type stuckWriter struct {
	header    http.Header
	mu        sync.Mutex
	deadline  time.Time
	deadlines []time.Time
	stuck     bool // when false, writes succeed at once
}

func (w *stuckWriter) Header() http.Header { return w.header }
func (w *stuckWriter) WriteHeader(int)     {}
func (w *stuckWriter) FlushError() error   { return nil }

func (w *stuckWriter) SetWriteDeadline(t time.Time) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.deadline = t
	w.deadlines = append(w.deadlines, t)
	return nil
}

func (w *stuckWriter) Write(b []byte) (int, error) {
	w.mu.Lock()
	stuck, deadline := w.stuck, w.deadline
	w.mu.Unlock()
	if !stuck {
		return len(b), nil
	}
	if deadline.IsZero() {
		select {} // Blocks for ever, like a write without a deadline.
	}
	time.Sleep(time.Until(deadline))
	return 0, os.ErrDeadlineExceeded
}

func TestWriteDeadline(t *testing.T) {
	t.Run("a stuck write fails after the deadline", func(t *testing.T) {
		sw := &stuckWriter{header: http.Header{}, stuck: true}
		w, err := NewWriter(sw)
		if err != nil {
			t.Fatalf("NewWriter() error = %v", err)
		}
		w.writeTimeout = 20 * time.Millisecond

		done := make(chan error, 1)
		go func() { done <- w.Event("delta", map[string]string{"text": "x"}) }()

		select {
		case err := <-done:
			if !errors.Is(err, os.ErrDeadlineExceeded) {
				t.Errorf("Event() error = %v, want os.ErrDeadlineExceeded", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("Event() is still blocked: no write deadline")
		}
	})

	t.Run("the deadline is cleared after a good write", func(t *testing.T) {
		sw := &stuckWriter{header: http.Header{}}
		w, err := NewWriter(sw)
		if err != nil {
			t.Fatalf("NewWriter() error = %v", err)
		}

		if err := w.Comment("keep-alive"); err != nil {
			t.Fatalf("Comment() error = %v", err)
		}

		if len(sw.deadlines) != 2 || sw.deadlines[0].IsZero() || !sw.deadlines[1].IsZero() {
			t.Errorf("deadlines = %v, want one set and then one cleared", sw.deadlines)
		}
	})
}
