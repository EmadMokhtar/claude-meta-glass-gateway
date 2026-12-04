package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testToken = "0123456789abcdef0123456789abcdef"

// okHandler answers 200 with "ok" and is the "next" handler in middleware tests.
var okHandler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	_, _ = io.WriteString(w, "ok")
})

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) errorBody {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var body errorBody
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	return body
}

func TestRequireToken(t *testing.T) {
	tests := []struct {
		name       string
		header     string // value of Authorization; empty means no header
		wantStatus int
	}{
		{name: "correct token", header: "Bearer " + testToken, wantStatus: http.StatusOK},
		{name: "scheme in lower case", header: "bearer " + testToken, wantStatus: http.StatusOK},
		{name: "no header", header: "", wantStatus: http.StatusUnauthorized},
		{name: "wrong token", header: "Bearer " + strings.Repeat("x", len(testToken)), wantStatus: http.StatusUnauthorized},
		{name: "token prefix only", header: "Bearer " + testToken[:10], wantStatus: http.StatusUnauthorized},
		{name: "token with extra text", header: "Bearer " + testToken + "x", wantStatus: http.StatusUnauthorized},
		{name: "wrong scheme", header: "Basic " + testToken, wantStatus: http.StatusUnauthorized},
		{name: "token without scheme", header: testToken, wantStatus: http.StatusUnauthorized},
		{name: "empty bearer", header: "Bearer ", wantStatus: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/turns", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()

			requireToken(testToken, okHandler).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus != http.StatusUnauthorized {
				return
			}
			if got := rec.Header().Get("WWW-Authenticate"); got != "Bearer" {
				t.Errorf("WWW-Authenticate = %q, want Bearer", got)
			}
			if body := decodeError(t, rec); body.Code != codeUnauthorized {
				t.Errorf("code = %q, want %q", body.Code, codeUnauthorized)
			}
		})
	}
}

func TestWithRequestID(t *testing.T) {
	tests := []struct {
		name     string
		incoming string
		wantSame bool // the incoming ID is kept
	}{
		{name: "no incoming ID", incoming: ""},
		{name: "valid incoming ID is kept", incoming: "app-1234_abc.5", wantSame: true},
		{name: "ID with a newline is replaced", incoming: "abc\nforged log line"},
		{name: "ID that is too long is replaced", incoming: strings.Repeat("a", 65)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var seen string
			next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				seen = requestIDFrom(r.Context())
			})
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil)
			if tt.incoming != "" {
				req.Header.Set("X-Request-ID", tt.incoming)
			}
			rec := httptest.NewRecorder()

			withRequestID(next).ServeHTTP(rec, req)

			if seen == "" {
				t.Fatal("handler saw no request ID in the context")
			}
			if got := rec.Header().Get("X-Request-ID"); got != seen {
				t.Errorf("X-Request-ID header = %q, context has %q", got, seen)
			}
			if tt.wantSame && seen != tt.incoming {
				t.Errorf("request ID = %q, want the incoming %q", seen, tt.incoming)
			}
			if !tt.wantSame && seen == tt.incoming {
				t.Errorf("request ID = %q, want a new ID", seen)
			}
		})
	}
}

func TestWithRequestIDIsUnique(t *testing.T) {
	ids := map[string]bool{}
	for range 100 {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil)
		withRequestID(okHandler).ServeHTTP(rec, req)
		ids[rec.Header().Get("X-Request-ID")] = true
	}
	if len(ids) != 100 {
		t.Errorf("got %d unique IDs from 100 requests", len(ids))
	}
}

func TestWithBodyLimit(t *testing.T) {
	const limit = 10

	readAll := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, codePayloadTooLarge, "too large")
			return
		}
		_, _ = io.WriteString(w, "ok")
	})

	tests := []struct {
		name          string
		body          string
		contentLength int64 // -1 means unknown length (chunked)
		wantStatus    int
	}{
		{name: "small body", body: "12345", contentLength: 5, wantStatus: http.StatusOK},
		{name: "body at the limit", body: "1234567890", contentLength: 10, wantStatus: http.StatusOK},
		{name: "declared length over the limit", body: "12345678901", contentLength: 11, wantStatus: http.StatusRequestEntityTooLarge},
		{name: "unknown length over the limit", body: "12345678901", contentLength: -1, wantStatus: http.StatusRequestEntityTooLarge},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/turns", strings.NewReader(tt.body))
			req.ContentLength = tt.contentLength
			rec := httptest.NewRecorder()

			withBodyLimit(limit, readAll).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusRequestEntityTooLarge {
				if body := decodeError(t, rec); body.Code != codePayloadTooLarge {
					t.Errorf("code = %q, want %q", body.Code, codePayloadTooLarge)
				}
			}
		})
	}
}

func TestWithLogging(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		_, _ = io.WriteString(w, "short and stout")
	})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/turns?x=1", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()

	withRequestID(withLogging(logger, next)).ServeHTTP(rec, req)

	var line map[string]any
	if err := json.Unmarshal(logs.Bytes(), &line); err != nil {
		t.Fatalf("log is not one JSON line: %v\n%s", err, logs.String())
	}
	want := map[string]any{
		"msg":        "http request",
		"method":     "POST",
		"path":       "/v1/turns",
		"status":     float64(http.StatusTeapot),
		"bytes":      float64(len("short and stout")),
		"request_id": rec.Header().Get("X-Request-ID"),
	}
	for key, value := range want {
		if line[key] != value {
			t.Errorf("log %s = %v, want %v", key, line[key], value)
		}
	}
	if _, ok := line["duration_ms"]; !ok {
		t.Error("log has no duration_ms")
	}
	if strings.Contains(logs.String(), testToken) {
		t.Error("the log contains the gateway token")
	}
}

func TestStatusRecorderKeepsFlush(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	var flushErr error
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		flushErr = http.NewResponseController(w).Flush()
	})
	rec := httptest.NewRecorder()

	withLogging(logger, next).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

	if flushErr != nil {
		t.Errorf("Flush through the logging wrapper: %v", flushErr)
	}
	if !rec.Flushed {
		t.Error("the underlying writer was not flushed")
	}
}
