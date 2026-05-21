// Package broker implements the local session daemon: a loopback websocket +
// HTTP server that brokers agent commands to live Hunk TUI sessions.
package broker

import (
	"fmt"
	"os"
	"strconv"
)

// Config is the resolved broker network configuration.
type Config struct {
	Host        string
	Port        int
	AllowRemote bool
}

const (
	defaultHost = "127.0.0.1"
	defaultPort = 47657
)

// ResolveConfig derives the broker config from the environment.
func ResolveConfig() Config {
	cfg := Config{Host: defaultHost, Port: defaultPort}
	if h := os.Getenv("GHUNK_MCP_HOST"); h != "" {
		cfg.Host = h
	}
	if p := os.Getenv("GHUNK_MCP_PORT"); p != "" {
		if n, err := strconv.Atoi(p); err == nil {
			cfg.Port = n
		}
	}
	if os.Getenv("GHUNK_MCP_UNSAFE_ALLOW_REMOTE") == "1" {
		cfg.AllowRemote = true
	}
	// Enforce loopback unless explicitly overridden.
	if !cfg.AllowRemote && cfg.Host != defaultHost && cfg.Host != "localhost" && cfg.Host != "::1" {
		cfg.Host = defaultHost
	}
	return cfg
}

// HTTPOrigin returns the http://host:port base URL.
func (c Config) HTTPOrigin() string { return fmt.Sprintf("http://%s:%d", c.Host, c.Port) }

// WSOrigin returns the ws://host:port/session URL.
func (c Config) WSOrigin() string { return fmt.Sprintf("ws://%s:%d/session", c.Host, c.Port) }

// Addr returns the host:port listen address.
func (c Config) Addr() string { return fmt.Sprintf("%s:%d", c.Host, c.Port) }
