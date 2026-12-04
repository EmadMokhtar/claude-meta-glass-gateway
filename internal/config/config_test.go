package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

// validToken is 32 characters, the shortest token that Load accepts.
const validToken = "0123456789abcdef0123456789abcdef"

// requiredEnv returns the two required variables with valid values.
// Each test case adds or overrides keys in a copy of this map.
func requiredEnv() map[string]string {
	return map[string]string{
		"ANTHROPIC_API_KEY": "sk-ant-test",
		"GATEWAY_TOKEN":     validToken,
	}
}

func withEnv(overrides map[string]string) map[string]string {
	env := requiredEnv()
	for k, v := range overrides {
		env[k] = v
	}
	return env
}

func defaultConfig() Config {
	return Config{
		AnthropicAPIKey:    "sk-ant-test",
		GatewayToken:       validToken,
		Model:              DefaultModel,
		MaxTokens:          DefaultMaxTokens,
		SystemPromptFile:   DefaultSystemPromptFile,
		ListenAddr:         DefaultListenAddr,
		SessionTTL:         DefaultSessionTTL,
		MaxHistoryMessages: DefaultMaxHistoryMessages,
		MaxBodyBytes:       DefaultMaxBodyBytes,
		UpstreamTimeout:    DefaultUpstreamTimeout,
		LogContent:         false,
	}
}

func TestLoad(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want func(c *Config)
	}{
		{
			name: "defaults",
			env:  requiredEnv(),
			want: func(*Config) {},
		},
		{
			name: "every variable set",
			env: withEnv(map[string]string{
				"CLAUDE_MODEL":         "claude-haiku-5-5",
				"MAX_TOKENS":           "800",
				"SYSTEM_PROMPT_FILE":   "/etc/gateway/system.md",
				"LISTEN_ADDR":          "127.0.0.1:9090",
				"SESSION_TTL":          "30m",
				"MAX_HISTORY_MESSAGES": "10",
				"MAX_BODY_BYTES":       "1024",
				"UPSTREAM_TIMEOUT":     "2m",
				"LOG_CONTENT":          "true",
			}),
			want: func(c *Config) {
				c.Model = "claude-haiku-5-5"
				c.MaxTokens = 800
				c.SystemPromptFile = "/etc/gateway/system.md"
				c.ListenAddr = "127.0.0.1:9090"
				c.SessionTTL = 30 * time.Minute
				c.MaxHistoryMessages = 10
				c.MaxBodyBytes = 1024
				c.UpstreamTimeout = 2 * time.Minute
				c.LogContent = true
			},
		},
		{
			name: "values are trimmed",
			env:  withEnv(map[string]string{"MAX_TOKENS": " 500 ", "LOG_CONTENT": " false "}),
			want: func(c *Config) { c.MaxTokens = 500 },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(func(key string) string { return tt.env[key] })
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			want := defaultConfig()
			tt.want(&want)
			if got != want {
				t.Errorf("Load() =\n%+v\nwant\n%+v", got, want)
			}
		})
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		// wantInError lists the variable names the error must mention.
		wantInError []string
	}{
		{name: "both secrets missing", env: map[string]string{}, wantInError: []string{"ANTHROPIC_API_KEY", "GATEWAY_TOKEN"}},
		{name: "token too short", env: withEnv(map[string]string{"GATEWAY_TOKEN": "short"}), wantInError: []string{"GATEWAY_TOKEN"}},
		{name: "empty model", env: withEnv(map[string]string{"CLAUDE_MODEL": "   "}), wantInError: []string{"CLAUDE_MODEL"}},
		{name: "max tokens not a number", env: withEnv(map[string]string{"MAX_TOKENS": "many"}), wantInError: []string{"MAX_TOKENS"}},
		{name: "max tokens zero", env: withEnv(map[string]string{"MAX_TOKENS": "0"}), wantInError: []string{"MAX_TOKENS"}},
		{name: "listen address without colon", env: withEnv(map[string]string{"LISTEN_ADDR": "8080"}), wantInError: []string{"LISTEN_ADDR"}},
		{name: "ttl not a duration", env: withEnv(map[string]string{"SESSION_TTL": "15"}), wantInError: []string{"SESSION_TTL"}},
		{name: "ttl negative", env: withEnv(map[string]string{"SESSION_TTL": "-1m"}), wantInError: []string{"SESSION_TTL"}},
		{name: "history smaller than one turn", env: withEnv(map[string]string{"MAX_HISTORY_MESSAGES": "1"}), wantInError: []string{"MAX_HISTORY_MESSAGES"}},
		{name: "body limit zero", env: withEnv(map[string]string{"MAX_BODY_BYTES": "0"}), wantInError: []string{"MAX_BODY_BYTES"}},
		{name: "upstream timeout zero", env: withEnv(map[string]string{"UPSTREAM_TIMEOUT": "0s"}), wantInError: []string{"UPSTREAM_TIMEOUT"}},
		{name: "log content not a boolean", env: withEnv(map[string]string{"LOG_CONTENT": "yes please"}), wantInError: []string{"LOG_CONTENT"}},
		{
			name:        "every problem is reported at once",
			env:         map[string]string{"MAX_TOKENS": "-5", "SESSION_TTL": "soon"},
			wantInError: []string{"ANTHROPIC_API_KEY", "GATEWAY_TOKEN", "MAX_TOKENS", "SESSION_TTL"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(func(key string) string { return tt.env[key] })
			if err == nil {
				t.Fatal("Load() error = nil, want an error")
			}
			for _, name := range tt.wantInError {
				if !strings.Contains(err.Error(), name) {
					t.Errorf("error %q does not mention %s", err, name)
				}
			}
		})
	}
}

func TestLoadErrorDoesNotContainSecrets(t *testing.T) {
	env := map[string]string{"ANTHROPIC_API_KEY": "sk-ant-secret-value", "GATEWAY_TOKEN": "short-secret"}
	_, err := Load(func(key string) string { return env[key] })
	if err == nil {
		t.Fatal("Load() error = nil, want an error for the short token")
	}
	for _, secret := range env {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error %q contains a secret value", err)
		}
	}
}

func TestLogValueHidesSecrets(t *testing.T) {
	cfg := defaultConfig()
	got := cfg.LogValue().String()
	for _, secret := range []string{cfg.AnthropicAPIKey, cfg.GatewayToken} {
		if strings.Contains(got, secret) {
			t.Errorf("LogValue() = %q, contains a secret", got)
		}
	}
	if !strings.Contains(got, cfg.Model) {
		t.Errorf("LogValue() = %q, want it to contain the model", got)
	}
	if cfg.LogValue().Kind() != slog.KindGroup {
		t.Errorf("LogValue() kind = %v, want a group", cfg.LogValue().Kind())
	}
}
