package broker

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/digni/ghunk/internal/wire"
)

// Client talks to a running broker daemon over HTTP, launching one on demand.
type Client struct {
	cfg  Config
	http *http.Client
}

// NewClient returns a broker client using the environment-resolved config.
func NewClient() *Client {
	return &Client{cfg: ResolveConfig(), http: &http.Client{Timeout: 30 * time.Second}}
}

// EnsureDaemon starts the daemon if the health endpoint is unreachable.
func (c *Client) EnsureDaemon() error {
	if c.ping() {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "daemon", "serve")
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.Stdin = nil
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if c.ping() {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("ghunk daemon did not become ready at %s", c.cfg.HTTPOrigin())
}

func (c *Client) ping() bool {
	resp, err := c.http.Get(c.cfg.HTTPOrigin() + "/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// Do posts a broker request and returns the decoded response body.
func (c *Client) Do(req wire.BrokerRequest) (json.RawMessage, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Post(c.cfg.HTTPOrigin()+"/broker", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		if e.Error != "" {
			return nil, fmt.Errorf("%s", e.Error)
		}
		return nil, fmt.Errorf("broker request failed: %s", resp.Status)
	}
	return data, nil
}

// WSURL returns the websocket session URL for TUI registration.
func (c *Client) WSURL() string { return c.cfg.WSOrigin() }
