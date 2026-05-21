package broker

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/digni/ghunk/internal/wire"
	"github.com/gorilla/websocket"
)

// TestBrokerRoundTrip exercises register -> list -> dispatch -> command-result
// over a real websocket against the broker server.
func TestBrokerRoundTrip(t *testing.T) {
	srv := NewServer(Config{Host: "127.0.0.1", Port: 0})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/session"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	reg := wire.Registration{
		RegistrationVersion: 2,
		SessionID:           "sess-1",
		RepoRoot:            "/repo",
		Cwd:                 "/repo",
		Info: wire.SessionInfo{
			InputKind: "vcs", Title: "Test", SourceLabel: "git diff",
			Files: []wire.SessionFile{{ID: "f1", Path: "a.go", HunkCount: 1}},
		},
	}
	if err := conn.WriteJSON(wire.ClientMessage{Type: wire.MsgRegister, Registration: &reg, Snapshot: &wire.Snapshot{}}); err != nil {
		t.Fatalf("register: %v", err)
	}

	// Wait for registration to land.
	waitFor(t, func() bool { return srv.mgr.sessionCount() == 1 })

	// list via HTTP.
	listResp := post(t, ts.URL, wire.BrokerRequest{Action: "list"})
	var listed struct {
		Sessions []wire.ListedSession `json:"sessions"`
	}
	mustUnmarshal(t, listResp, &listed)
	if len(listed.Sessions) != 1 || listed.Sessions[0].SessionID != "sess-1" {
		t.Fatalf("list returned %+v", listed.Sessions)
	}

	// Session goroutine: reply to any dispatched command.
	go func() {
		var msg wire.ServerMessage
		if err := conn.ReadJSON(&msg); err != nil {
			return
		}
		ok := true
		result, _ := json.Marshal(map[string]any{"navigated": true})
		_ = conn.WriteJSON(wire.ClientMessage{
			Type: wire.MsgCommandResult, RequestID: msg.RequestID, OK: &ok, Result: result,
		})
	}()

	params, _ := json.Marshal(wire.NavigateInput{FilePath: "a.go", HunkNumber: 1})
	navResp := post(t, ts.URL, wire.BrokerRequest{
		Action:   "navigate",
		Selector: &wire.Selector{SessionID: "sess-1"},
		Params:   params,
	})
	if !strings.Contains(string(navResp), "navigated") {
		t.Fatalf("navigate result missing: %s", navResp)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}

func post(t *testing.T, base string, req wire.BrokerRequest) []byte {
	t.Helper()
	body, _ := json.Marshal(req)
	resp, err := http.Post(base+"/broker", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, buf.String())
	}
	return buf.Bytes()
}

func mustUnmarshal(t *testing.T, data []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("unmarshal: %v (%s)", err, data)
	}
}
