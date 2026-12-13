package session

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"additiongame/internal/game"
	"additiongame/internal/protocol"

	"github.com/coder/websocket"
)

// ConnectionState is emitted on "connection:update" events.
type ConnectionState struct {
	Status  string `json:"status"` // "connected" | "reconnecting" | "disconnected"
	Message string `json:"message,omitempty"`
}

// RemoteCallbacks decouples RemoteSession from Wails event emission.
type RemoteCallbacks struct {
	OnLobbyUpdate func(protocol.LobbyView)
	OnGameUpdate  func(SessionUpdate)
	OnConnection  func(ConnectionState)
}

// RemoteSession is the Go-side WebSocket client connecting to addition-server (Section 2.2, 9.4).
// React never opens its own WebSocket; all network state flows through this single authoritative client.
type RemoteSession struct {
	mu        sync.Mutex
	sessionID string
	serverURL string
	roomCode  string
	playerID  game.PlayerID
	token     string
	callbacks RemoteCallbacks

	lobby  protocol.LobbyView
	view   *game.GameView
	events []game.Event

	ctx    context.Context
	cancel context.CancelFunc
	conn   *websocket.Conn
	msgSeq atomic.Uint64
}

func CreateRemoteRoom(sessionID, serverURL, nickname, avatarKey string, maxPlayers int, cb RemoteCallbacks) (*RemoteSession, error) {
	base := strings.TrimRight(strings.TrimSpace(serverURL), "/")
	body, _ := json.Marshal(protocol.CreateRoomRequest{
		Nickname:   nickname,
		AvatarKey:  avatarKey,
		MaxPlayers: maxPlayers,
	})
	resp, err := http.Post(base+"/api/v1/rooms", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("connect server failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		var ep protocol.ErrorPayload
		_ = json.NewDecoder(resp.Body).Decode(&ep)
		return nil, fmt.Errorf("%s: %s", ep.Code, ep.Message)
	}
	var out protocol.CreateRoomResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return startRemoteSession(sessionID, base, out.RoomCode, out.PlayerID, out.Token, out.Lobby, cb), nil
}

func JoinRemoteRoom(sessionID, serverURL, roomCode, nickname, avatarKey string, cb RemoteCallbacks) (*RemoteSession, error) {
	base := strings.TrimRight(strings.TrimSpace(serverURL), "/")
	code := strings.ToUpper(strings.TrimSpace(roomCode))
	body, _ := json.Marshal(protocol.JoinRoomRequest{
		Nickname:  nickname,
		AvatarKey: avatarKey,
	})
	resp, err := http.Post(base+"/api/v1/rooms/"+code+"/join", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("connect server failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		var ep protocol.ErrorPayload
		_ = json.NewDecoder(resp.Body).Decode(&ep)
		return nil, fmt.Errorf("%s: %s", ep.Code, ep.Message)
	}
	var out protocol.JoinRoomResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return startRemoteSession(sessionID, base, out.RoomCode, out.PlayerID, out.Token, out.Lobby, cb), nil
}

func startRemoteSession(sessionID, baseURL, code string, pid game.PlayerID, token string, lobby protocol.LobbyView, cb RemoteCallbacks) *RemoteSession {
	ctx, cancel := context.WithCancel(context.Background())
	rs := &RemoteSession{
		sessionID: sessionID,
		serverURL: baseURL,
		roomCode:  code,
		playerID:  pid,
		token:     token,
		callbacks: cb,
		lobby:     lobby,
		ctx:       ctx,
		cancel:    cancel,
	}
	go rs.connectLoop()
	return rs
}

func (r *RemoteSession) SessionID() string        { return r.sessionID }
func (r *RemoteSession) PlayerID() game.PlayerID  { return r.playerID }
func (r *RemoteSession) Lobby() protocol.LobbyView {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lobby
}

func (r *RemoteSession) View() *game.GameView {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.view == nil {
		return nil
	}
	cp := *r.view
	return &cp
}

func (r *RemoteSession) Events() []game.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]game.Event, len(r.events))
	copy(out, r.events)
	return out
}

func (r *RemoteSession) Close() {
	_ = r.send(protocol.MsgLeaveRoom, nil)
	r.cancel()
	r.mu.Lock()
	if r.conn != nil {
		_ = r.conn.Close(websocket.StatusNormalClosure, "leave")
		r.conn = nil
	}
	r.mu.Unlock()
}

func (r *RemoteSession) SetReady(ready bool) error {
	return r.send(protocol.MsgSetReady, protocol.SetReadyPayload{Ready: ready})
}

func (r *RemoteSession) StartMatch() error {
	return r.send(protocol.MsgStartMatch, nil)
}

func (r *RemoteSession) SubmitCommand(cmd game.Command) error {
	return r.send(protocol.MsgCommand, cmd)
}

func (r *RemoteSession) PreviewTouch(src, dst game.CounterRef) (game.TouchPreview, error) {
	r.mu.Lock()
	v := r.view
	r.mu.Unlock()
	if v == nil {
		return game.TouchPreview{}, fmt.Errorf("no active match view")
	}
	var srcP, dstP *game.PlayerView
	for i := range v.Players {
		if v.Players[i].ID == src.PlayerID {
			srcP = &v.Players[i]
		}
		if v.Players[i].ID == dst.PlayerID {
			dstP = &v.Players[i]
		}
	}
	if srcP == nil || dstP == nil || src.Index < 0 || src.Index > 1 || dst.Index < 0 || dst.Index > 1 {
		return game.TouchPreview{}, fmt.Errorf("invalid counter ref")
	}
	before := srcP.Counters[src.Index].Value
	targetVal := dstP.Counters[dst.Index].Value
	after := (before + targetVal) % 10
	counters := [2]int{srcP.Counters[0].Value, srcP.Counters[1].Value}
	counters[src.Index] = after
	cfg := game.DefaultRuleConfig()
	specs := game.DefaultRegistry(cfg).ResolveTriggeredEffects(counters, after, cfg)
	effects := make([]game.TriggeredEffectSummary, len(specs))
	for i, sp := range specs {
		effects[i] = game.TriggeredEffectSummary{ID: sp.ID, Name: sp.Name, Kind: sp.Kind, IsCombo: sp.IsCombo}
	}
	return game.TouchPreview{
		Source:      src,
		Target:      dst,
		Before:      before,
		TargetValue: targetVal,
		After:       after,
		Changed:     after != before,
		Effects:     effects,
	}, nil
}

func (r *RemoteSession) send(typ protocol.MsgType, payload any) error {
	r.mu.Lock()
	conn := r.conn
	r.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("not connected to room server")
	}
	msgID := fmt.Sprintf("m-%d", r.msgSeq.Add(1))
	data, err := protocol.MarshalEnvelope(typ, msgID, payload)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.ctx, 4*time.Second)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, data)
}

func (r *RemoteSession) connectLoop() {
	backoff := time.Second
	for {
		if r.ctx.Err() != nil {
			return
		}
		wsURL := r.serverURL
		if strings.HasPrefix(wsURL, "https://") {
			wsURL = "wss://" + strings.TrimPrefix(wsURL, "https://")
		} else if strings.HasPrefix(wsURL, "http://") {
			wsURL = "ws://" + strings.TrimPrefix(wsURL, "http://")
		}
		wsURL += "/api/v1/ws"

		dialCtx, cancel := context.WithTimeout(r.ctx, 6*time.Second)
		conn, _, err := websocket.Dial(dialCtx, wsURL, &websocket.DialOptions{
			HTTPHeader: http.Header{
				"Authorization": []string{"Bearer " + r.token},
			},
		})
		cancel()
		if err != nil {
			if r.callbacks.OnConnection != nil {
				r.callbacks.OnConnection(ConnectionState{Status: "reconnecting", Message: err.Error()})
			}
			select {
			case <-r.ctx.Done():
				return
			case <-time.After(backoff):
				backoff *= 2
				if backoff > 10*time.Second {
					backoff = 10 * time.Second
				}
				continue
			}
		}

		backoff = time.Second
		conn.SetReadLimit(1024 * 1024)
		r.mu.Lock()
		r.conn = conn
		r.mu.Unlock()

		if r.callbacks.OnConnection != nil {
			r.callbacks.OnConnection(ConnectionState{Status: "connected"})
		}

		_ = r.send(protocol.MsgHello, protocol.HelloPayload{
			ProtocolVersion: protocol.ProtocolVersion,
			RuleVersion:     game.RuleVersion,
		})

		for {
			_, data, err := conn.Read(r.ctx)
			if err != nil {
				break
			}
			r.handleIncoming(data)
		}

		r.mu.Lock()
		if r.conn == conn {
			r.conn = nil
		}
		r.mu.Unlock()
		_ = conn.Close(websocket.StatusGoingAway, "")
		if r.ctx.Err() != nil {
			if r.callbacks.OnConnection != nil {
				r.callbacks.OnConnection(ConnectionState{Status: "disconnected"})
			}
			return
		}
	}
}

func (r *RemoteSession) handleIncoming(data []byte) {
	var env protocol.Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return
	}
	switch env.Type {
	case protocol.MsgWelcome:
		var wp protocol.WelcomePayload
		if json.Unmarshal(env.Payload, &wp) == nil {
			r.mu.Lock()
			r.lobby = wp.Lobby
			r.mu.Unlock()
			if r.callbacks.OnLobbyUpdate != nil {
				r.callbacks.OnLobbyUpdate(wp.Lobby)
			}
		}
	case protocol.MsgLobbyUpdate:
		var lv protocol.LobbyView
		if json.Unmarshal(env.Payload, &lv) == nil {
			r.mu.Lock()
			r.lobby = lv
			r.mu.Unlock()
			if r.callbacks.OnLobbyUpdate != nil {
				r.callbacks.OnLobbyUpdate(lv)
			}
		}
	case protocol.MsgGameSnapshot:
		var sp protocol.GameSnapshotPayload
		if json.Unmarshal(env.Payload, &sp) == nil {
			r.mu.Lock()
			v := sp.View
			r.view = &v
			r.events = append([]game.Event(nil), sp.Events...)
			r.mu.Unlock()
			if r.callbacks.OnGameUpdate != nil {
				fromSeq := uint64(1)
				toSeq := v.LastEventSeq
				if len(sp.Events) > 0 {
					fromSeq = sp.Events[0].Seq
					toSeq = sp.Events[len(sp.Events)-1].Seq
				}
				r.callbacks.OnGameUpdate(SessionUpdate{
					SessionID:      r.sessionID,
					MatchID:        sp.MatchID,
					Version:        sp.Version,
					FromEventSeq:   fromSeq,
					ToEventSeq:     toSeq,
					Events:         sp.Events,
					View:           v,
					ActiveActor:    r.playerID,
					DeadlineUnixMs: sp.DeadlineUnixMs,
				})
			}
		}
	case protocol.MsgGameUpdate:
		var up protocol.GameUpdatePayload
		if json.Unmarshal(env.Payload, &up) == nil {
			r.mu.Lock()
			v := up.View
			r.view = &v
			r.events = append(r.events, up.Events...)
			r.mu.Unlock()
			if r.callbacks.OnGameUpdate != nil {
				r.callbacks.OnGameUpdate(SessionUpdate{
					SessionID:      r.sessionID,
					MatchID:        up.MatchID,
					Version:        up.Version,
					FromEventSeq:   up.FromEventSeq,
					ToEventSeq:     up.ToEventSeq,
					Events:         up.Events,
					View:           v,
					ActiveActor:    r.playerID,
					DeadlineUnixMs: up.DeadlineUnixMs,
				})
			}
		}
	}
}
