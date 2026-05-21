package session

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/digni/ghunk/internal/broker"
	"github.com/digni/ghunk/internal/wire"
	"github.com/gorilla/websocket"
)

// CommandHandler processes a broker-dispatched command and returns a result.
type CommandHandler func(command string, input json.RawMessage) (any, error)

// Bridge maintains a session's websocket connection to the broker.
type Bridge struct {
	registration wire.Registration
	handler      CommandHandler

	mu     sync.Mutex
	conn   *websocket.Conn
	closed bool
	snap   wire.Snapshot
}

// NewBridge creates a bridge for a registration and command handler.
func NewBridge(reg wire.Registration, handler CommandHandler) *Bridge {
	return &Bridge{registration: reg, handler: handler}
}

// Start ensures the daemon is running, connects, registers, and begins serving
// commands in the background. Failures are silent: brokering is best-effort.
func (b *Bridge) Start(initial wire.Snapshot) {
	b.snap = initial
	go func() {
		c := broker.NewClient()
		if err := c.EnsureDaemon(); err != nil {
			return
		}
		conn, _, err := websocket.DefaultDialer.Dial(c.WSURL(), nil)
		if err != nil {
			return
		}
		b.mu.Lock()
		if b.closed {
			b.mu.Unlock()
			_ = conn.Close()
			return
		}
		b.conn = conn
		b.mu.Unlock()

		_ = conn.WriteJSON(wire.ClientMessage{
			Type:         wire.MsgRegister,
			Registration: &b.registration,
			Snapshot:     &initial,
		})

		go b.heartbeatLoop()
		b.readLoop(conn)
	}()
}

func (b *Bridge) heartbeatLoop() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		b.mu.Lock()
		conn, closed := b.conn, b.closed
		b.mu.Unlock()
		if closed || conn == nil {
			return
		}
		if err := conn.WriteJSON(wire.ClientMessage{Type: wire.MsgHeartbeat, SessionID: b.registration.SessionID}); err != nil {
			return
		}
	}
}

func (b *Bridge) readLoop(conn *websocket.Conn) {
	for {
		var msg wire.ServerMessage
		if err := conn.ReadJSON(&msg); err != nil {
			return
		}
		if msg.Type != wire.MsgCommand {
			continue
		}
		result, err := b.handler(msg.Command, msg.Input)
		reply := wire.ClientMessage{Type: wire.MsgCommandResult, RequestID: msg.RequestID}
		ok := err == nil
		reply.OK = &ok
		if err != nil {
			reply.Error = err.Error()
		} else {
			raw, _ := json.Marshal(result)
			reply.Result = raw
		}
		b.mu.Lock()
		_ = conn.WriteJSON(reply)
		b.mu.Unlock()
	}
}

// UpdateSnapshot pushes new UI state to the broker.
func (b *Bridge) UpdateSnapshot(snap wire.Snapshot) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.snap = snap
	if b.conn == nil || b.closed {
		return
	}
	_ = b.conn.WriteJSON(wire.ClientMessage{Type: wire.MsgSnapshot, SessionID: b.registration.SessionID, Snapshot: &snap})
}

// Close tears down the bridge connection.
func (b *Bridge) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	if b.conn != nil {
		_ = b.conn.Close()
	}
}
