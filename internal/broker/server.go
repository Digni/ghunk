package broker

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/digni/ghunk/internal/version"
	"github.com/digni/ghunk/internal/wire"
	"github.com/gorilla/websocket"
)

// Server hosts the websocket session endpoint and HTTP control API.
type Server struct {
	cfg       Config
	mgr       *Manager
	startedAt time.Time
	upgrader  websocket.Upgrader
}

// NewServer constructs a broker server bound to cfg.
func NewServer(cfg Config) *Server {
	return &Server{
		cfg:       cfg,
		mgr:       NewManager(),
		startedAt: time.Now(),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  64 * 1024,
			WriteBufferSize: 64 * 1024,
			CheckOrigin:     func(*http.Request) bool { return true },
		},
	}
}

// Handler returns the HTTP mux for the broker.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/session", s.handleSession)
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/broker/capabilities", s.handleCapabilities)
	mux.HandleFunc("/broker", s.handleBroker)
	return mux
}

// wsConn adapts a websocket connection to the manager's conn interface.
type wsConn struct {
	c  *websocket.Conn
	wm sync.Mutex
}

func (w *wsConn) send(msg wire.ServerMessage) error {
	w.wm.Lock()
	defer w.wm.Unlock()
	return w.c.WriteJSON(msg)
}

func (w *wsConn) close() { _ = w.c.Close() }

func (s *Server) handleSession(rw http.ResponseWriter, r *http.Request) {
	c, err := s.upgrader.Upgrade(rw, r, nil)
	if err != nil {
		return
	}
	conn := &wsConn{c: c}
	defer s.mgr.dropSocket(conn)

	c.SetReadLimit(maxPatchBytesPerFile * 4)
	for {
		_, data, err := c.ReadMessage()
		if err != nil {
			return
		}
		var msg wire.ClientMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}
		switch msg.Type {
		case wire.MsgRegister:
			if msg.Registration != nil {
				snap := wire.Snapshot{}
				if msg.Snapshot != nil {
					snap = *msg.Snapshot
				}
				s.mgr.register(conn, *msg.Registration, snap)
			}
		case wire.MsgSnapshot:
			if msg.Snapshot != nil {
				s.mgr.updateSnapshot(msg.SessionID, *msg.Snapshot)
			}
		case wire.MsgHeartbeat:
			s.mgr.heartbeat(msg.SessionID)
		case wire.MsgCommandResult:
			ok := msg.OK != nil && *msg.OK
			s.mgr.resolveCommandResult(msg.RequestID, ok, msg.Result, msg.Error)
		}
	}
}

func (s *Server) handleHealth(rw http.ResponseWriter, r *http.Request) {
	writeJSON(rw, http.StatusOK, map[string]any{
		"ok":              true,
		"pid":             pid(),
		"sessions":        s.mgr.sessionCount(),
		"pendingCommands": s.mgr.pendingCount(),
		"startedAt":       s.startedAt.Format(time.RFC3339),
		"uptimeMs":        time.Since(s.startedAt).Milliseconds(),
	})
}

func (s *Server) handleCapabilities(rw http.ResponseWriter, r *http.Request) {
	writeJSON(rw, http.StatusOK, map[string]any{
		"version":       version.SessionAPIVersion,
		"daemonVersion": version.SessionDaemonVersion,
		"actions": []string{
			"list", "get", "context", "review", "navigate", "reload",
			"comment-add", "comment-apply", "comment-list", "comment-rm", "comment-clear",
		},
	})
}

func (s *Server) handleBroker(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(rw, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var req wire.BrokerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(rw, http.StatusBadRequest, "invalid request body")
		return
	}
	resp, err := s.route(req)
	if err != nil {
		writeError(rw, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(rw, http.StatusOK, resp)
}

// route dispatches a broker action to read-only projections or live commands.
func (s *Server) route(req wire.BrokerRequest) (any, error) {
	switch req.Action {
	case "list":
		return map[string]any{"sessions": s.listSessions()}, nil
	case "get":
		e, err := s.mgr.resolveSelector(req.Selector)
		if err != nil {
			return nil, err
		}
		return map[string]any{"session": listed(e)}, nil
	case "context":
		e, err := s.mgr.resolveSelector(req.Selector)
		if err != nil {
			return nil, err
		}
		return map[string]any{"context": buildContext(e)}, nil
	case "review":
		e, err := s.mgr.resolveSelector(req.Selector)
		if err != nil {
			return nil, err
		}
		var p struct {
			IncludePatch bool `json:"includePatch"`
			IncludeNotes bool `json:"includeNotes"`
		}
		_ = json.Unmarshal(req.Params, &p)
		return map[string]any{"review": buildReview(e, p.IncludePatch, p.IncludeNotes)}, nil
	case "comment-list":
		e, err := s.mgr.resolveSelector(req.Selector)
		if err != nil {
			return nil, err
		}
		var p struct {
			FilePath string `json:"filePath"`
			Type     string `json:"type"`
		}
		_ = json.Unmarshal(req.Params, &p)
		return map[string]any{"comments": listComments(e, p.FilePath, p.Type)}, nil
	case "navigate":
		var in wire.NavigateInput
		_ = json.Unmarshal(req.Params, &in)
		return s.dispatchResult(req.Selector, wire.CmdNavigateToHunk, in)
	case "reload":
		return s.dispatchResult(req.Selector, wire.CmdReloadSession, json.RawMessage(req.Params))
	case "comment-add":
		var in wire.CommentInput
		_ = json.Unmarshal(req.Params, &in)
		return s.dispatchResult(req.Selector, wire.CmdComment, in)
	case "comment-apply":
		var in wire.CommentBatchInput
		_ = json.Unmarshal(req.Params, &in)
		return s.dispatchResult(req.Selector, wire.CmdCommentBatch, in)
	case "comment-rm":
		var in wire.CommentInput
		_ = json.Unmarshal(req.Params, &in)
		return s.dispatchResult(req.Selector, wire.CmdRemoveComment, in)
	case "comment-clear":
		var in wire.ClearInput
		_ = json.Unmarshal(req.Params, &in)
		return s.dispatchResult(req.Selector, wire.CmdClearComments, in)
	}
	return nil, errUnknownAction(req.Action)
}

func (s *Server) dispatchResult(sel *wire.Selector, command string, input any) (any, error) {
	result, err := s.mgr.dispatch(sel, command, input)
	if err != nil {
		return nil, err
	}
	return map[string]any{"result": json.RawMessage(result)}, nil
}

func (s *Server) listSessions() []wire.ListedSession {
	entries := s.mgr.snapshotAll()
	out := make([]wire.ListedSession, 0, len(entries))
	for _, e := range entries {
		out = append(out, listed(e))
	}
	return out
}

func writeJSON(rw http.ResponseWriter, status int, v any) {
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(status)
	_ = json.NewEncoder(rw).Encode(v)
}

func writeError(rw http.ResponseWriter, status int, msg string) {
	writeJSON(rw, status, map[string]any{"error": msg})
}
