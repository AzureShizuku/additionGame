package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"additiongame/internal/protocol"
	"additiongame/internal/room"

	"github.com/coder/websocket"
)

const (
	maxHTTPBodyBytes = 32 * 1024
	maxWSReadBytes   = 64 * 1024
)

// Server exposes the HTTP room API and authenticated WebSocket endpoint (Section 9.2, 9.5).
type Server struct {
	mgr     *room.Manager
	mux     *http.ServeMux
	connSeq atomic.Uint64
}

func NewServer(mgr *room.Manager) *Server {
	s := &Server{
		mgr: mgr,
		mux: http.NewServeMux(),
	}
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("POST /api/v1/rooms", s.handleCreateRoom)
	s.mux.HandleFunc("POST /api/v1/rooms/{code}/join", s.handleJoinRoom)
	s.mux.HandleFunc("GET /api/v1/ws", s.handleWS)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func readLimitedJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	data, err := io.ReadAll(io.LimitReader(r.Body, maxHTTPBodyBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxHTTPBodyBytes {
		return fmt.Errorf("request body exceeds %d bytes", maxHTTPBodyBytes)
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, dst)
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":          "ok",
		"protocolVersion": protocol.ProtocolVersion,
	})
}

func (s *Server) handleCreateRoom(w http.ResponseWriter, r *http.Request) {
	var req protocol.CreateRoomRequest
	if err := readLimitedJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, protocol.ErrorPayload{
			Code:    "INVALID_COMMAND",
			Message: err.Error(),
		})
		return
	}
	resp, code, err := s.mgr.CreateRoom(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, protocol.ErrorPayload{
			Code:    code,
			Message: err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (s *Server) handleJoinRoom(w http.ResponseWriter, r *http.Request) {
	roomCode := r.PathValue("code")
	var req protocol.JoinRoomRequest
	if err := readLimitedJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, protocol.ErrorPayload{
			Code:    "INVALID_COMMAND",
			Message: err.Error(),
		})
		return
	}
	resp, code, err := s.mgr.JoinRoom(roomCode, req)
	if err != nil {
		status := http.StatusBadRequest
		if code == "ROOM_NOT_FOUND" {
			status = http.StatusNotFound
		}
		writeJSON(w, status, protocol.ErrorPayload{
			Code:    code,
			Message: err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	authHeader := r.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		writeJSON(w, http.StatusUnauthorized, protocol.ErrorPayload{
			Code:    "UNAUTHORIZED",
			Message: "missing Bearer token in Authorization header",
		})
		return
	}
	token := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	rm, pid, ok := s.mgr.Authenticate(token)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, protocol.ErrorPayload{
			Code:    "UNAUTHORIZED",
			Message: "invalid or expired session token",
		})
		return
	}

	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(maxWSReadBytes)

	ctx, cancel := context.WithCancel(r.Context())
	connID := fmt.Sprintf("c-%d", s.connSeq.Add(1))
	handle := &room.ClientHandle{
		PlayerID: pid,
		ConnID:   connID,
		Send:     make(chan []byte, 32),
		Cancel:   cancel,
	}

	// Writer goroutine drains bounded Send channel.
	go func() {
		defer ws.Close(websocket.StatusNormalClosure, "")
		for {
			select {
			case <-ctx.Done():
				return
			case msg, open := <-handle.Send:
				if !open {
					return
				}
				wctx, wcancel := context.WithTimeout(ctx, 5*time.Second)
				err := ws.Write(wctx, websocket.MessageText, msg)
				wcancel()
				if err != nil {
					cancel()
					return
				}
			}
		}
	}()

	defer func() {
		cancel()
		rm.DetachClient(pid, connID)
	}()

	// Expect HELLO as first message (or auto-attach on HELLO).
	attached := false
	for {
		_, data, err := ws.Read(ctx)
		if err != nil {
			return
		}
		var env protocol.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			continue
		}
		if !attached {
			var hp protocol.HelloPayload
			if env.Type == protocol.MsgHello && len(env.Payload) > 0 {
				_ = json.Unmarshal(env.Payload, &hp)
			}
			rm.AttachClient(handle, hp, env.MessageID)
			attached = true
			if env.Type == protocol.MsgHello {
				continue
			}
		}
		rm.HandleMessage(pid, env)
	}
}
