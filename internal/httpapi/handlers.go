package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/sse"
	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/turn"
)

type handlers struct {
	opts Options
}

// validSessionID limits session IDs to characters that are safe in logs and
// URL paths. A UUID matches.
var validSessionID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// turnRequest is the body of POST /v1/turns. Unknown fields are ignored,
// so that a newer app works with an older gateway.
type turnRequest struct {
	SessionID string `json:"session_id"`
	Text      string `json:"text"`
	// Locale and Capabilities are accepted but not used in Milestone 1.
	Locale       string   `json:"locale"`
	Capabilities []string `json:"capabilities"`
	// Image is not supported before Milestone 5. It is kept raw so that the
	// handler can reject it instead of ignoring it.
	Image json.RawMessage `json:"image"`
}

// postTurn handles POST /v1/turns. Errors found before the stream starts
// get a JSON error body with a 4xx status. Once the stream has started,
// the status is 200 and errors arrive as SSE "error" events.
func (h *handlers) postTurn(w http.ResponseWriter, r *http.Request) {
	req, bad := decodeTurn(r.Body)
	if bad != nil {
		writeError(w, bad.status, bad.code, bad.message)
		return
	}

	// The only error of Begin is session.ErrBusy.
	tr, err := h.opts.Turns.Begin(req.SessionID)
	if err != nil {
		writeError(w, http.StatusConflict, codeSessionBusy, "Another turn of this session is still running.")
		return
	}
	// Run releases the session on every normal path. This defer also
	// releases it after a panic, which net/http recovers; otherwise the
	// session would stay busy for ever. A second release does nothing.
	defer tr.Abort()

	stream, err := sse.NewWriter(w)
	if err != nil {
		h.opts.Logger.ErrorContext(r.Context(), "start SSE stream", "request_id", requestIDFrom(r.Context()), "error", err)
		return
	}
	stopKeepAlive := stream.KeepAlive(h.opts.KeepAlive)
	// Deferred too, so that nothing writes to the response after a panic.
	defer stopKeepAlive()
	res := tr.Run(r.Context(), req.Text, stream)
	stopKeepAlive()

	h.logTurn(r, req, res)
}

// badRequest is a request that the gateway refuses before the stream starts.
type badRequest struct {
	status  int
	code    string
	message string
}

const sessionIDRule = "session_id must be 1 to 128 letters, digits, dots, hyphens or underscores."

// decodeTurn reads and checks the request body.
func decodeTurn(body io.Reader) (turnRequest, *badRequest) {
	var req turnRequest
	dec := json.NewDecoder(body)
	err := dec.Decode(&req)
	if err == nil && dec.More() {
		err = errors.New("the body holds more than one JSON value")
	}
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return req, &badRequest{http.StatusRequestEntityTooLarge, codePayloadTooLarge, "The request body is too large."}
	case err != nil:
		return req, &badRequest{http.StatusBadRequest, codeBadRequest, "The body must be one JSON object with session_id and text."}
	case !validSessionID.MatchString(req.SessionID):
		return req, &badRequest{http.StatusBadRequest, codeBadRequest, sessionIDRule}
	case strings.TrimSpace(req.Text) == "":
		return req, &badRequest{http.StatusBadRequest, codeBadRequest, "text must not be empty."}
	case len(req.Image) > 0 && !bytes.Equal(req.Image, []byte("null")):
		return req, &badRequest{http.StatusBadRequest, codeBadRequest, "image is not supported yet."}
	}
	return req, nil
}

// deleteSession handles DELETE /v1/sessions/{session_id}. It answers 204
// also when the session does not exist, so the app can call it at any time.
func (h *handlers) deleteSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("session_id")
	if !validSessionID.MatchString(id) {
		writeError(w, http.StatusBadRequest, codeBadRequest, sessionIDRule)
		return
	}
	h.opts.Sessions.Delete(id)
	w.WriteHeader(http.StatusNoContent)
}

// logTurn writes the one log line per turn that the plan asks for.
func (h *handlers) logTurn(r *http.Request, req turnRequest, res turn.Result) {
	attrs := []slog.Attr{
		slog.String("request_id", requestIDFrom(r.Context())),
		slog.String("session_id", req.SessionID),
		slog.String("turn_id", res.TurnID),
		slog.String("model", h.opts.Model),
		slog.String("outcome", string(res.Outcome)),
		slog.String("stop_reason", res.StopReason),
		slog.Int64("input_tokens", res.Usage.InputTokens),
		slog.Int64("output_tokens", res.Usage.OutputTokens),
		slog.Int64("first_token_ms", res.FirstToken.Milliseconds()),
		slog.Int64("total_ms", res.Total.Milliseconds()),
		slog.Bool("saved", res.Saved),
	}
	level := slog.LevelInfo
	if res.Outcome == turn.OutcomeError {
		level = slog.LevelWarn
		attrs = append(attrs, slog.String("error_code", res.ErrorCode))
	}
	if res.Err != nil {
		attrs = append(attrs, slog.String("error", res.Err.Error()))
	}
	if h.opts.LogContent {
		attrs = append(attrs, slog.String("text", req.Text))
	}
	h.opts.Logger.LogAttrs(r.Context(), level, "turn", attrs...)
}
