// Package httpapi holds the HTTP router, the handlers and the middleware of
// the gateway. The contract with the app is api/openapi.yaml.
package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/session"
	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/sse"
	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/turn"
)

// Options are the dependencies and settings of the router.
type Options struct {
	Logger       *slog.Logger
	GatewayToken string
	MaxBodyBytes int64
	// Model is the Claude model name. It is used only in the logs.
	Model    string
	Turns    *turn.Service
	Sessions *session.Store
	// LogContent adds the user's text to the turn log line.
	LogContent bool
	// KeepAlive is the interval of SSE comment lines.
	// Zero means sse.KeepAliveInterval.
	KeepAlive time.Duration
}

// NewRouter returns the handler for all gateway endpoints.
//
// Every request gets a request ID, a log line and the body limit.
// Every path under /v1/ needs the gateway token, also paths that do not
// exist, so that the gateway does not show its routes to strangers.
func NewRouter(opts Options) http.Handler {
	if opts.KeepAlive == 0 {
		opts.KeepAlive = sse.KeepAliveInterval
	}
	h := &handlers{opts: opts}

	v1 := http.NewServeMux()
	v1.HandleFunc("POST /v1/turns", h.postTurn)
	v1.HandleFunc("DELETE /v1/sessions/{session_id}", h.deleteSession)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealth)
	mux.Handle("/v1/", requireToken(opts.GatewayToken, v1))

	return withRequestID(withLogging(opts.Logger, withBodyLimit(opts.MaxBodyBytes, mux)))
}

// handleHealth is the liveness check. It needs no authentication.
func handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, `{"status":"ok"}`+"\n")
}
