package sse

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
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
