// Package config reads the gateway configuration from environment variables.
//
// Milestone 0 reads only LISTEN_ADDR. Milestone 1 adds the other variables
// from the "Configuration" table in docs/PLAN.md, with validation.
package config

import (
	"fmt"
	"net"
)

// DefaultListenAddr is the address the gateway listens on when LISTEN_ADDR is not set.
const DefaultListenAddr = ":8080"

// Config is the validated gateway configuration.
type Config struct {
	// ListenAddr is the host and port of the HTTP server, for example ":8080".
	ListenAddr string
}

// Load builds a Config from the environment. Pass os.Getenv in production,
// and a map lookup in tests, so that tests do not change the process environment.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{ListenAddr: DefaultListenAddr}

	if v := getenv("LISTEN_ADDR"); v != "" {
		cfg.ListenAddr = v
	}
	if _, _, err := net.SplitHostPort(cfg.ListenAddr); err != nil {
		return Config{}, fmt.Errorf("LISTEN_ADDR %q must be host:port or :port: %w", cfg.ListenAddr, err)
	}

	return cfg, nil
}
