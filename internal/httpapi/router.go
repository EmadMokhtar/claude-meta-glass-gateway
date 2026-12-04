// Package httpapi holds the HTTP router, the handlers and the middleware of the gateway.
//
// Milestone 0 serves only GET /healthz. Milestone 1 adds the /v1 endpoints and the
// middleware for the token check, request ID, logging and body limit.
// The contract is api/openapi.yaml.
package httpapi

import (
	"io"
	"net/http"
)

// NewRouter returns the handler for all gateway endpoints.
func NewRouter() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealth)
	return mux
}

// handleHealth is the liveness check. It needs no authentication.
func handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, `{"status":"ok"}`+"\n")
}
