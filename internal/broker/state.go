package broker

import (
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/digni/ghunk/internal/wire"
	"github.com/google/uuid"
)

// limits mirror the original broker safety caps.
const (
	maxFilesPerRegistration = 1000
	maxHunksPerFile         = 100
	maxPatchBytesPerFile    = 256 * 1024
	maxLiveComments         = 1000
	maxReviewNotes          = 1000
	defaultCommandTimeout   = 15 * time.Second
	staleSessionTTL         = 45 * time.Second
)

// conn is the minimal transport the manager needs to push messages.
type conn interface {
	send(msg wire.ServerMessage) error
	close()
}

// sessionEntry is one registered session.
type sessionEntry struct {
	registration wire.Registration
	snapshot     wire.Snapshot
	socket       conn
	connectedAt  time.Time
	lastSeenAt   time.Time
}

// pendingCommand awaits a session's command-result.
type pendingCommand struct {
	sessionID string
	done      chan commandOutcome
	timer     *time.Timer
}

type commandOutcome struct {
	ok     bool
	result json.RawMessage
	err    string
}

// Manager is the thread-safe broker state.
type Manager struct {
	mu       sync.Mutex
	sessions map[string]*sessionEntry
	bySocket map[conn]string
	pending  map[string]*pendingCommand
}

// NewManager returns an empty broker state.
func NewManager() *Manager {
	return &Manager{
		sessions: map[string]*sessionEntry{},
		bySocket: map[conn]string{},
		pending:  map[string]*pendingCommand{},
	}
}

// register stores or replaces a session, clamping oversized payloads.
func (m *Manager) register(c conn, reg wire.Registration, snap wire.Snapshot) {
	clampRegistration(&reg)
	clampSnapshot(&snap)

	m.mu.Lock()
	defer m.mu.Unlock()

	if existing, ok := m.sessions[reg.SessionID]; ok && existing.socket != c {
		// Reject pending commands tied to the stale socket and replace it.
		m.failPendingForSocket(existing.socket, "session reconnected")
		delete(m.bySocket, existing.socket)
		existing.socket.close()
	}
	now := time.Now()
	m.sessions[reg.SessionID] = &sessionEntry{
		registration: reg,
		snapshot:     snap,
		socket:       c,
		connectedAt:  now,
		lastSeenAt:   now,
	}
	m.bySocket[c] = reg.SessionID
}

func (m *Manager) updateSnapshot(sessionID string, snap wire.Snapshot) {
	clampSnapshot(&snap)
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.sessions[sessionID]; ok {
		e.snapshot = snap
		e.lastSeenAt = time.Now()
	}
}

func (m *Manager) heartbeat(sessionID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.sessions[sessionID]; ok {
		e.lastSeenAt = time.Now()
	}
}

// resolveCommandResult delivers a command-result to its waiter.
func (m *Manager) resolveCommandResult(requestID string, ok bool, result json.RawMessage, errMsg string) {
	m.mu.Lock()
	pc, found := m.pending[requestID]
	if found {
		delete(m.pending, requestID)
	}
	m.mu.Unlock()
	if !found {
		return
	}
	pc.timer.Stop()
	pc.done <- commandOutcome{ok: ok, result: result, err: errMsg}
}

// dropSocket removes a session whose socket closed and fails its commands.
func (m *Manager) dropSocket(c conn) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sessionID, ok := m.bySocket[c]
	if !ok {
		return
	}
	delete(m.bySocket, c)
	if e, ok := m.sessions[sessionID]; ok && e.socket == c {
		delete(m.sessions, sessionID)
	}
	m.failPendingForSocket(c, "session disconnected")
}

// failPendingForSocket rejects all pending commands routed to a socket's
// session. Caller holds the lock.
func (m *Manager) failPendingForSocket(c conn, reason string) {
	sessionID := m.bySocket[c]
	for id, pc := range m.pending {
		if pc.sessionID == sessionID {
			delete(m.pending, id)
			pc.timer.Stop()
			pc.done <- commandOutcome{ok: false, err: reason}
		}
	}
}

// pruneStale removes sessions not seen within the TTL.
func (m *Manager) pruneStale() {
	m.mu.Lock()
	defer m.mu.Unlock()
	cutoff := time.Now().Add(-staleSessionTTL)
	for id, e := range m.sessions {
		if e.lastSeenAt.Before(cutoff) {
			delete(m.bySocket, e.socket)
			e.socket.close()
			delete(m.sessions, id)
		}
	}
}

func (m *Manager) sessionCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

func (m *Manager) pendingCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.pending)
}

// resolveSelector finds a single session matching the selector.
func (m *Manager) resolveSelector(sel *wire.Selector) (*sessionEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.sessions) == 0 {
		return nil, errors.New("no live Hunk sessions are registered")
	}
	if sel == nil {
		if len(m.sessions) == 1 {
			for _, e := range m.sessions {
				return e, nil
			}
		}
		return nil, errors.New("multiple sessions registered; specify a selector")
	}
	if sel.SessionID != "" {
		if e, ok := m.sessions[sel.SessionID]; ok {
			return e, nil
		}
		return nil, errors.New("no session with that id")
	}
	target := sel.RepoRoot
	matchPath := false
	if target == "" {
		target = sel.SessionPath
		matchPath = true
	}
	for _, e := range m.sessions {
		if matchPath && e.registration.Cwd == target {
			return e, nil
		}
		if !matchPath && e.registration.RepoRoot == target {
			return e, nil
		}
	}
	return nil, errors.New("no session matches the selector")
}

// dispatch sends a command to the selected session and waits for the result.
func (m *Manager) dispatch(sel *wire.Selector, command string, input any) (json.RawMessage, error) {
	entry, err := m.resolveSelector(sel)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	requestID := uuid.NewString()
	pc := &pendingCommand{sessionID: entry.registration.SessionID, done: make(chan commandOutcome, 1)}

	m.mu.Lock()
	pc.timer = time.AfterFunc(defaultCommandTimeout, func() {
		m.resolveCommandResult(requestID, false, nil, "command timed out")
	})
	m.pending[requestID] = pc
	socket := entry.socket
	m.mu.Unlock()

	if err := socket.send(wire.ServerMessage{Type: wire.MsgCommand, RequestID: requestID, Command: command, Input: payload}); err != nil {
		m.resolveCommandResult(requestID, false, nil, "failed to deliver command")
	}

	out := <-pc.done
	if !out.ok {
		if out.err == "" {
			out.err = "command failed"
		}
		return nil, errors.New(out.err)
	}
	return out.result, nil
}

// snapshotAll returns a copy of every session for read-only projections.
func (m *Manager) snapshotAll() []*sessionEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*sessionEntry, 0, len(m.sessions))
	for _, e := range m.sessions {
		out = append(out, e)
	}
	return out
}

func clampRegistration(reg *wire.Registration) {
	if len(reg.Info.Files) > maxFilesPerRegistration {
		reg.Info.Files = reg.Info.Files[:maxFilesPerRegistration]
	}
	for i := range reg.Info.Files {
		f := &reg.Info.Files[i]
		if len(f.Hunks) > maxHunksPerFile {
			f.Hunks = f.Hunks[:maxHunksPerFile]
		}
		if len(f.Patch) > maxPatchBytesPerFile {
			f.Patch = f.Patch[:maxPatchBytesPerFile]
		}
	}
}

func clampSnapshot(snap *wire.Snapshot) {
	if len(snap.State.LiveComments) > maxLiveComments {
		snap.State.LiveComments = snap.State.LiveComments[:maxLiveComments]
	}
	if len(snap.State.ReviewNotes) > maxReviewNotes {
		snap.State.ReviewNotes = snap.State.ReviewNotes[:maxReviewNotes]
	}
}
