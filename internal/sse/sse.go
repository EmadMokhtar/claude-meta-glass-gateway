// Package sse writes server-sent events (SSE) to an HTTP response.
//
// SSE is a text format for a stream of small messages over one open HTTP
// response. Each event is an "event:" line, a "data:" line and an empty line.
// A line that starts with ":" is a comment; clients ignore it. The gateway
// sends a comment every 15 seconds so that proxies do not close a quiet
// connection.
package sse

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// KeepAliveInterval is how often the gateway sends a comment line on a quiet stream.
const KeepAliveInterval = 15 * time.Second

// WriteTimeout limits how long one write may block. A write blocks when the
// client keeps the connection open but stops reading, for example a phone
// that lost its network. Without a limit, the turn would never end.
// The http.Server has no WriteTimeout because a whole stream can be long;
// this limit is for one write only.
const WriteTimeout = 10 * time.Second

// Writer writes events to one HTTP response and flushes after each one.
// It is safe for use by several goroutines: the keep-alive goroutine and
// the handler write through the same Writer.
type Writer struct {
	mu           sync.Mutex
	w            io.Writer
	rc           *http.ResponseController
	writeTimeout time.Duration
}

// NewWriter sets the SSE response headers, sends the 200 status and flushes.
// It fails when the ResponseWriter cannot flush, because then the client
// would get the whole answer at once at the end.
func NewWriter(w http.ResponseWriter) (*Writer, error) {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	// Asks nginx and similar proxies not to buffer the response.
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	rc := http.NewResponseController(w)
	if err := rc.Flush(); err != nil {
		return nil, fmt.Errorf("flush SSE headers: %w", err)
	}
	return &Writer{w: w, rc: rc, writeTimeout: WriteTimeout}, nil
}

// Event writes one event. data is encoded as JSON on a single line.
func (s *Writer) Event(name string, data any) error {
	if name == "" || strings.ContainsAny(name, "\r\n") {
		return fmt.Errorf("invalid SSE event name %q", name)
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode %s event: %w", name, err)
	}
	// json.Marshal escapes newlines inside strings, so payload is one line.
	return s.write("event: " + name + "\ndata: " + string(payload) + "\n\n")
}

// Comment writes a comment line. Clients ignore it.
func (s *Writer) Comment(text string) error {
	if strings.ContainsAny(text, "\r\n") {
		return errors.New("SSE comment must be one line")
	}
	return s.write(": " + text + "\n\n")
}

// KeepAlive starts a goroutine that writes a comment line every interval.
// It stops by itself when a write fails, for example after the client has
// gone. Call the returned function before the handler returns: it stops the
// goroutine and waits for it, so that nothing writes to the response after
// the handler has finished. Calling it more than once is safe.
func (s *Writer) KeepAlive(interval time.Duration) (stop func()) {
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if s.Comment("keep-alive") != nil {
					return
				}
			}
		}
	})

	var once sync.Once
	return func() {
		once.Do(func() { close(done) })
		wg.Wait()
	}
}

// write sends text and flushes it, with a deadline for both. After a good
// write it clears the deadline, so that the deadline cannot hit a later
// request on the same keep-alive connection. A ResponseWriter that cannot
// set deadlines, such as httptest.ResponseRecorder, writes without one.
func (s *Writer) write(text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.setDeadline(time.Now().Add(s.writeTimeout)); err != nil {
		return err
	}
	if _, err := io.WriteString(s.w, text); err != nil {
		return fmt.Errorf("write SSE: %w", err)
	}
	if err := s.rc.Flush(); err != nil {
		return fmt.Errorf("flush SSE: %w", err)
	}
	return s.setDeadline(time.Time{})
}

func (s *Writer) setDeadline(t time.Time) error {
	if err := s.rc.SetWriteDeadline(t); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return fmt.Errorf("set SSE write deadline: %w", err)
	}
	return nil
}
