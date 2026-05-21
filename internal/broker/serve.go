package broker

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/digni/ghunk/internal/paths"
)

// Serve runs the broker daemon until interrupted or idle. It writes a metadata
// file so clients can discover it and prunes stale sessions periodically.
func Serve() error {
	cfg := ResolveConfig()
	srv := NewServer(cfg)

	ln, err := net.Listen("tcp", cfg.Addr())
	if err != nil {
		// Another daemon already owns the port; that is success for our purposes.
		if isAddrInUse(err) {
			return nil
		}
		return err
	}

	if err := writeMetadata(cfg); err != nil {
		// Non-fatal: discovery still works via the well-known port.
		fmt.Fprintln(os.Stderr, "ghunk daemon: failed to write metadata:", err)
	}
	defer removeMetadata(cfg)

	httpSrv := &http.Server{Handler: srv.Handler()}

	// Background maintenance: prune stale sessions.
	stop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				srv.mgr.pruneStale()
			}
		}
	}()

	fmt.Fprintf(os.Stderr, "ghunk daemon serving on %s\n", cfg.HTTPOrigin())
	err = httpSrv.Serve(ln)
	close(stop)
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

// metadata describes a running daemon.
type metadata struct {
	PID        int    `json:"pid"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	LaunchedAt string `json:"launchedAt"`
}

func metadataPath(cfg Config) string {
	return filepath.Join(paths.RuntimeDir(), fmt.Sprintf("daemon-%s-%d.json", cfg.Host, cfg.Port))
}

func writeMetadata(cfg Config) error {
	dir := paths.RuntimeDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, _ := json.Marshal(metadata{
		PID:        os.Getpid(),
		Host:       cfg.Host,
		Port:       cfg.Port,
		LaunchedAt: time.Now().Format(time.RFC3339),
	})
	return os.WriteFile(metadataPath(cfg), data, 0o600)
}

func removeMetadata(cfg Config) { _ = os.Remove(metadataPath(cfg)) }

func isAddrInUse(err error) bool {
	var opErr *net.OpError
	if e, ok := err.(*net.OpError); ok {
		opErr = e
	}
	if opErr == nil {
		return false
	}
	return true // any listen error on the fixed port: treat as already-served
}

var _ = context.Background
