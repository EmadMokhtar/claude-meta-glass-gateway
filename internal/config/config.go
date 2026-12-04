// Package config reads the gateway configuration from environment variables
// and checks it. The variables are listed in the "Configuration" table of
// docs/PLAN.md and in README.md.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"
)

// Default values for the optional variables.
const (
	DefaultModel              = "claude-sonnet-5-5"
	DefaultMaxTokens          = 400
	DefaultSystemPromptFile   = "prompts/system.md"
	DefaultListenAddr         = ":8080"
	DefaultSessionTTL         = 15 * time.Minute
	DefaultMaxHistoryMessages = 40
	DefaultMaxBodyBytes       = 8 << 20 // 8 MB
	DefaultUpstreamTimeout    = 60 * time.Second
)

// MinGatewayTokenLength is the shortest GATEWAY_TOKEN that Load accepts.
// `openssl rand -hex 32` prints 64 characters.
const MinGatewayTokenLength = 32

// Config is the checked gateway configuration.
//
// AnthropicAPIKey and GatewayToken are secrets. Do not log a Config directly
// with fmt; use it as a slog value, which calls LogValue and hides them.
type Config struct {
	AnthropicAPIKey    string        // ANTHROPIC_API_KEY, required
	GatewayToken       string        // GATEWAY_TOKEN, required
	Model              string        // CLAUDE_MODEL
	MaxTokens          int64         // MAX_TOKENS, upper limit for one answer
	SystemPromptFile   string        // SYSTEM_PROMPT_FILE
	ListenAddr         string        // LISTEN_ADDR, host:port or :port
	SessionTTL         time.Duration // SESSION_TTL, idle time before a session is removed
	MaxHistoryMessages int           // MAX_HISTORY_MESSAGES
	MaxBodyBytes       int64         // MAX_BODY_BYTES
	UpstreamTimeout    time.Duration // UPSTREAM_TIMEOUT, limit for one call to Claude
	LogContent         bool          // LOG_CONTENT, log the user's text when true
}

// Load builds a Config from the environment. Pass os.Getenv in production,
// and a map lookup in tests, so that tests do not change the process environment.
//
// Load checks every variable and returns all problems together, so that one
// start-up attempt shows everything that must be fixed. Error messages never
// contain the values of the two secrets.
func Load(getenv func(string) string) (Config, error) {
	get := func(key string) string { return strings.TrimSpace(getenv(key)) }
	var errs []error

	cfg := Config{
		AnthropicAPIKey:  get("ANTHROPIC_API_KEY"),
		GatewayToken:     get("GATEWAY_TOKEN"),
		Model:            DefaultModel,
		SystemPromptFile: DefaultSystemPromptFile,
		ListenAddr:       DefaultListenAddr,
	}

	if cfg.AnthropicAPIKey == "" {
		errs = append(errs, errors.New("ANTHROPIC_API_KEY is required"))
	}
	switch {
	case cfg.GatewayToken == "":
		errs = append(errs, errors.New("GATEWAY_TOKEN is required"))
	case len(cfg.GatewayToken) < MinGatewayTokenLength:
		errs = append(errs, fmt.Errorf("GATEWAY_TOKEN must be at least %d characters; create one with: openssl rand -hex 32", MinGatewayTokenLength))
	}

	// A value of only spaces is a mistake, not a request for the default.
	if getenv("CLAUDE_MODEL") != "" {
		cfg.Model = get("CLAUDE_MODEL")
		if cfg.Model == "" {
			errs = append(errs, errors.New("CLAUDE_MODEL must not be empty"))
		}
	}
	if v := get("SYSTEM_PROMPT_FILE"); v != "" {
		cfg.SystemPromptFile = v
	}

	if v := get("LISTEN_ADDR"); v != "" {
		cfg.ListenAddr = v
	}
	if _, _, err := net.SplitHostPort(cfg.ListenAddr); err != nil {
		errs = append(errs, fmt.Errorf("LISTEN_ADDR %q must be host:port or :port: %w", cfg.ListenAddr, err))
	}

	var err error
	if cfg.MaxTokens, err = positiveInt(get("MAX_TOKENS"), DefaultMaxTokens); err != nil {
		errs = append(errs, fmt.Errorf("MAX_TOKENS: %w", err))
	}
	if cfg.MaxBodyBytes, err = positiveInt(get("MAX_BODY_BYTES"), DefaultMaxBodyBytes); err != nil {
		errs = append(errs, fmt.Errorf("MAX_BODY_BYTES: %w", err))
	}
	maxHistory, err := positiveInt(get("MAX_HISTORY_MESSAGES"), DefaultMaxHistoryMessages)
	switch {
	case err != nil:
		errs = append(errs, fmt.Errorf("MAX_HISTORY_MESSAGES: %w", err))
	case maxHistory < 2:
		// One turn is a user message and an assistant message.
		errs = append(errs, errors.New("MAX_HISTORY_MESSAGES must be at least 2, the size of one turn"))
	}
	cfg.MaxHistoryMessages = int(maxHistory)

	if cfg.SessionTTL, err = positiveDuration(get("SESSION_TTL"), DefaultSessionTTL); err != nil {
		errs = append(errs, fmt.Errorf("SESSION_TTL: %w", err))
	}
	if cfg.UpstreamTimeout, err = positiveDuration(get("UPSTREAM_TIMEOUT"), DefaultUpstreamTimeout); err != nil {
		errs = append(errs, fmt.Errorf("UPSTREAM_TIMEOUT: %w", err))
	}

	if v := get("LOG_CONTENT"); v != "" {
		if cfg.LogContent, err = strconv.ParseBool(v); err != nil {
			errs = append(errs, fmt.Errorf("LOG_CONTENT %q must be true or false", v))
		}
	}

	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	return cfg, nil
}

// LogValue implements slog.LogValuer. It leaves out the two secrets.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("model", c.Model),
		slog.Int64("max_tokens", c.MaxTokens),
		slog.String("system_prompt_file", c.SystemPromptFile),
		slog.String("listen_addr", c.ListenAddr),
		slog.String("session_ttl", c.SessionTTL.String()),
		slog.Int("max_history_messages", c.MaxHistoryMessages),
		slog.Int64("max_body_bytes", c.MaxBodyBytes),
		slog.String("upstream_timeout", c.UpstreamTimeout.String()),
		slog.Bool("log_content", c.LogContent),
	)
}

func positiveInt(v string, def int64) (int64, error) {
	if v == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a whole number", v)
	}
	if n <= 0 {
		return 0, fmt.Errorf("%d must be greater than 0", n)
	}
	return n, nil
}

func positiveDuration(v string, def time.Duration) (time.Duration, error) {
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%q is not a duration such as 90s or 15m", v)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s must be greater than 0", d)
	}
	return d, nil
}
