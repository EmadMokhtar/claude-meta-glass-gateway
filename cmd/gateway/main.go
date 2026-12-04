// Command gateway runs the Claude Meta Glass gateway: the HTTP service between
// the iOS app and the Claude API. It reads its configuration from the environment.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/claude"
	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/config"
	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/httpapi"
	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/session"
	"github.com/EmadMokhtar/claude-meta-glass-gateway/internal/turn"
)

const shutdownTimeout = 10 * time.Second

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("gateway stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	system, err := loadSystemPrompt(cfg.SystemPromptFile)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store := session.NewStore(cfg.SessionTTL, cfg.MaxHistoryMessages)
	go store.Run(ctx, sweepInterval(cfg.SessionTTL))

	client := claude.NewAnthropic(cfg.AnthropicAPIKey, cfg.Model, cfg.MaxTokens)
	srv := &http.Server{
		Addr: cfg.ListenAddr,
		Handler: httpapi.NewRouter(httpapi.Options{
			Logger:       logger,
			GatewayToken: cfg.GatewayToken,
			MaxBodyBytes: cfg.MaxBodyBytes,
			Model:        cfg.Model,
			Turns:        turn.NewService(client, store, system, cfg.UpstreamTimeout),
			Sessions:     store,
			LogContent:   cfg.LogContent,
		}),
		ReadHeaderTimeout: 10 * time.Second,
		// No WriteTimeout on purpose: the answers are long SSE streams.
		// The time limit for one call to Claude is UPSTREAM_TIMEOUT, set with a context.
		IdleTimeout: 120 * time.Second,
		ErrorLog:    slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("gateway listening", "config", cfg)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("listen on %s: %w", cfg.ListenAddr, err)
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		// An answer is still streaming after the grace time. Closing the
		// connection cancels its call to Claude.
		logger.Warn("closing open streams", "error", err)
		if err := srv.Close(); err != nil {
			return fmt.Errorf("close: %w", err)
		}
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

// loadSystemPrompt reads the system prompt. An empty file is an error,
// because the prompt is what makes the answers short and speakable.
func loadSystemPrompt(path string) (string, error) {
	b, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return "", fmt.Errorf("read SYSTEM_PROMPT_FILE: %w", err)
	}
	prompt := strings.TrimSpace(string(b))
	if prompt == "" {
		return "", fmt.Errorf("SYSTEM_PROMPT_FILE %s is empty", path)
	}
	return prompt, nil
}

// sweepInterval is how often expired sessions are removed from memory:
// a quarter of the TTL, between one second and one minute.
func sweepInterval(ttl time.Duration) time.Duration {
	return min(max(ttl/4, time.Second), time.Minute)
}
