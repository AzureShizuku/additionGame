package room

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"additiongame/internal/bot"
	"additiongame/internal/game"
	"additiongame/internal/protocol"
)

const (
	inboxBufferSize     = 128
	clientSendQueueSize = 32
)

// Config controls room timeouts and limits.
type Config struct {
	TurnTimeout   time.Duration
	RescueTimeout time.Duration
	SeedOverride  uint64 // Non-zero for deterministic tests (I01).
}

func DefaultConfig() Config {
	return Config{
		TurnTimeout:   30 * time.Second,
		RescueTimeout: 15 * time.Second,
	}
}

// ClientHandle represents a connected WebSocket writer bound to a player in the room.
type ClientHandle struct {
	PlayerID game.PlayerID
	ConnID   string
	Send     chan []byte
	Cancel   context.CancelFunc
}

type memberState struct {
	id            game.PlayerID
	name          string
	avatarKey     string
	token         string
	ready         bool
	connected     bool
	isBot         bool
	botDifficulty bot.Difficulty
	joinedOrder   int
}

type idemKey struct {
	actorID   game.PlayerID
	commandID string
}

type idemEntry struct {
	payloadHash string
	version     uint64
}

type actorAction func(*Room)

// Room is a single-goroutine Room Actor owning room membership, engine state, timers, and client queues (Section 9.3).
type Room struct {
	code       string
	cfg        Config
	maxPlayers int
	status     protocol.RoomStatus
	hostID     game.PlayerID
	members    []*memberState
	clients    map[game.PlayerID]*ClientHandle
	nextSeq    int
	matchSeq   int

	engine      *game.Engine
	events      []game.Event
	idempotency map[idemKey]idemEntry
	botRNG      game.RNGState

	timerGen       uint64
	activeTimer    *time.Timer
	deadlineUnixMs int64

	inbox  chan actorAction
	closed chan struct{}
	onDone func(code string)
}

func newRoom(code string, maxPlayers int, cfg Config, onDone func(string)) *Room {
	if maxPlayers < 2 || maxPlayers > 4 {
		maxPlayers = 4
	}
	r := &Room{
		code:        code,
		cfg:         cfg,
		maxPlayers:  maxPlayers,
		status:      protocol.RoomWaiting,
		clients:     make(map[game.PlayerID]*ClientHandle),
		idempotency: make(map[idemKey]idemEntry),
		inbox:       make(chan actorAction, inboxBufferSize),
		closed:      make(chan struct{}),
		onDone:      onDone,
	}
	go r.run()
	return r
}

func (r *Room) run() {
	defer func() {
		r.stopTimer()
		for _, ch := range r.clients {
			if ch.Cancel != nil {
				ch.Cancel()
			}
			close(ch.Send)
		}
		r.clients = nil
		close(r.closed)
		if r.onDone != nil {
			r.onDone(r.code)
		}
	}()

	for fn := range r.inbox {
		fn(r)
		if r.status == protocol.RoomClosed {
			return
		}
	}
}

func (r *Room) do(fn actorAction) bool {
	select {
	case <-r.closed:
		return false
	case r.inbox <- fn:
		return true
	}
}

func (r *Room) Close() {
	r.do(func(rm *Room) {
		rm.status = protocol.RoomClosed
	})
	<-r.closed
}

// AddMember registers a human player into a WAITING room and returns their LobbyView.
func (r *Room) AddMember(pid game.PlayerID, name, avatarKey, token string) (protocol.LobbyView, string, error) {
	type res struct {
		lobby protocol.LobbyView
		code  string
		err   error
	}
	ch := make(chan res, 1)
	ok := r.do(func(rm *Room) {
		if rm.status != protocol.RoomWaiting {
			ch <- res{code: "ROOM_IN_PROGRESS", err: fmt.Errorf("room %s is not accepting new players", rm.code)}
			return
		}
		if len(rm.members) >= rm.maxPlayers {
			ch <- res{code: "ROOM_FULL", err: fmt.Errorf("room %s is full", rm.code)}
			return
		}
		rm.nextSeq++
		m := &memberState{
			id:          pid,
			name:        name,
			avatarKey:   avatarKey,
			token:       token,
			ready:       false,
			connected:   false,
			joinedOrder: rm.nextSeq,
		}
		rm.members = append(rm.members, m)
		if rm.hostID == "" {
			rm.hostID = pid
		}
		lobby := rm.lobbyViewLocked()
		rm.broadcastLobbyLocked()
		ch <- res{lobby: lobby}
	})
	if !ok {
		return protocol.LobbyView{}, "ROOM_NOT_FOUND", fmt.Errorf("room closed")
	}
	out := <-ch
	return out.lobby, out.code, out.err
}

// AttachClient binds a WS connection to a player inside the actor and atomically sends WELCOME/LOBBY/SNAPSHOT (I04).
func (r *Room) AttachClient(handle *ClientHandle, hello protocol.HelloPayload, msgID string) {
	r.do(func(rm *Room) {
		if hello.ProtocolVersion != 0 && hello.ProtocolVersion != protocol.ProtocolVersion {
			rm.sendToHandle(handle, protocol.MsgError, msgID, protocol.ErrorPayload{
				MessageID: msgID,
				Code:      "INCOMPATIBLE_PROTOCOL",
				Message:   fmt.Sprintf("unsupported protocol version %d", hello.ProtocolVersion),
			})
			if handle.Cancel != nil {
				handle.Cancel()
			}
			return
		}
		if hello.RuleVersion != "" && hello.RuleVersion != game.RuleVersion {
			rm.sendToHandle(handle, protocol.MsgError, msgID, protocol.ErrorPayload{
				MessageID: msgID,
				Code:      "INCOMPATIBLE_RULES",
				Message:   fmt.Sprintf("unsupported rule version %s", hello.RuleVersion),
			})
			if handle.Cancel != nil {
				handle.Cancel()
			}
			return
		}

		m := rm.findMemberLocked(handle.PlayerID)
		if m == nil {
			rm.sendToHandle(handle, protocol.MsgError, msgID, protocol.ErrorPayload{
				MessageID: msgID,
				Code:      "UNAUTHORIZED",
				Message:   "player not in room",
			})
			if handle.Cancel != nil {
				handle.Cancel()
			}
			return
		}

		// Replace any previous connection for the same player cleanly.
		if old, exists := rm.clients[handle.PlayerID]; exists {
			if old.Cancel != nil {
				old.Cancel()
			}
			close(old.Send)
		}
		rm.clients[handle.PlayerID] = handle
		m.connected = true

		rm.sendToHandle(handle, protocol.MsgWelcome, msgID, protocol.WelcomePayload{
			RoomCode:    rm.code,
			PlayerID:    handle.PlayerID,
			RuleVersion: game.RuleVersion,
			Lobby:       rm.lobbyViewLocked(),
		})
		rm.broadcastLobbyLocked()

		if rm.engine != nil && (rm.status == protocol.RoomPlaying || rm.status == protocol.RoomFinished) {
			view := rm.engine.ViewFor(handle.PlayerID)
			rm.sendToHandle(handle, protocol.MsgGameSnapshot, "", protocol.GameSnapshotPayload{
				MatchID:        view.MatchID,
				Version:        view.Version,
				View:           view,
				Events:         append([]game.Event(nil), rm.events...),
				DeadlineUnixMs: rm.deadlineUnixMs,
			})
		}
	})
}

// DetachClient marks a player disconnected without removing their seat (Section 9.2).
func (r *Room) DetachClient(pid game.PlayerID, connID string) {
	r.do(func(rm *Room) {
		cur, ok := rm.clients[pid]
		if !ok || cur.ConnID != connID {
			return
		}
		delete(rm.clients, pid)
		close(cur.Send)
		if m := rm.findMemberLocked(pid); m != nil {
			m.connected = false
		}
		rm.broadcastLobbyLocked()
	})
}

// HandleMessage routes an authenticated client envelope into the Room Actor.
func (r *Room) HandleMessage(pid game.PlayerID, env protocol.Envelope) {
	r.do(func(rm *Room) {
		handle := rm.clients[pid]
		switch env.Type {
		case protocol.MsgSetReady:
			var p protocol.SetReadyPayload
			if err := json.Unmarshal(env.Payload, &p); err != nil {
				rm.sendErr(handle, env.MessageID, "INVALID_COMMAND", "invalid SET_READY payload", 0)
				return
			}
			if rm.status != protocol.RoomWaiting {
				rm.sendErr(handle, env.MessageID, "ROOM_IN_PROGRESS", "cannot change ready during match", 0)
				return
			}
			if m := rm.findMemberLocked(pid); m != nil {
				m.ready = p.Ready
				rm.broadcastLobbyLocked()
			}

		case protocol.MsgStartMatch:
			if rm.status != protocol.RoomWaiting {
				rm.sendErr(handle, env.MessageID, "ROOM_IN_PROGRESS", "match already started", 0)
				return
			}
			if pid != rm.hostID {
				rm.sendErr(handle, env.MessageID, "UNAUTHORIZED", "only host can start match", 0)
				return
			}
			if len(rm.members) < 2 || len(rm.members) > 4 {
				rm.sendErr(handle, env.MessageID, "INVALID_COMMAND", "need 2 to 4 players to start", 0)
				return
			}
			for _, m := range rm.members {
				if !m.isBot && !m.ready {
					rm.sendErr(handle, env.MessageID, "INVALID_COMMAND", fmt.Sprintf("player %s is not ready", m.name), 0)
					return
				}
			}
			rm.startMatchLocked()

		case protocol.MsgRematch:
			if rm.status != protocol.RoomFinished {
				rm.sendErr(handle, env.MessageID, "INVALID_COMMAND", "rematch only available after finish", 0)
				return
			}
			if pid != rm.hostID {
				rm.sendErr(handle, env.MessageID, "UNAUTHORIZED", "only host can restart lobby", 0)
				return
			}
			rm.status = protocol.RoomWaiting
			rm.engine = nil
			rm.events = nil
			rm.stopTimer()
			for _, m := range rm.members {
				if !m.isBot {
					m.ready = false
				}
			}
			rm.broadcastLobbyLocked()

		case protocol.MsgLeaveRoom:
			rm.handleLeaveLocked(pid)

		case protocol.MsgGetSnapshot:
			if rm.engine == nil {
				rm.sendErr(handle, env.MessageID, "INVALID_COMMAND", "no active match", 0)
				return
			}
			view := rm.engine.ViewFor(pid)
			rm.sendToHandle(handle, protocol.MsgGameSnapshot, env.MessageID, protocol.GameSnapshotPayload{
				MatchID:        view.MatchID,
				Version:        view.Version,
				View:           view,
				Events:         append([]game.Event(nil), rm.events...),
				DeadlineUnixMs: rm.deadlineUnixMs,
			})

		case protocol.MsgCommand:
			var cmd game.Command
			if err := json.Unmarshal(env.Payload, &cmd); err != nil {
				rm.sendErr(handle, env.MessageID, "INVALID_COMMAND", "invalid COMMAND payload", 0)
				return
			}
			rm.applyPlayerCommandLocked(pid, env.MessageID, cmd, handle)

		default:
			rm.sendErr(handle, env.MessageID, "INVALID_COMMAND", fmt.Sprintf("unknown message type %q", env.Type), 0)
		}
	})
}

func (r *Room) startMatchLocked() {
	r.matchSeq++
	matchID := fmt.Sprintf("%s-m%d", r.code, r.matchSeq)
	seed := r.cfg.SeedOverride
	keepOrder := false
	if seed == 0 {
		seed = uint64(time.Now().UnixNano())
	} else {
		keepOrder = true
	}

	pcfg := make([]game.PlayerConfig, len(r.members))
	for i, m := range r.members {
		pcfg[i] = game.PlayerConfig{
			ID:          m.id,
			Name:        m.name,
			CharacterID: "default",
		}
	}

	eng, err := game.NewMatch(game.MatchConfig{
		MatchID:       matchID,
		Players:       pcfg,
		KeepSeatOrder: keepOrder,
	}, seed)
	if err != nil {
		return
	}

	r.engine = eng
	r.events = eng.InitEvents()
	r.idempotency = make(map[idemKey]idemEntry)
	r.botRNG = game.RNGState{Seed: seed ^ 0xbeef, State: seed ^ 0xbeef, Algorithm: "splitmix64-v1"}
	r.status = protocol.RoomPlaying
	r.scheduleTimerLocked()
	r.broadcastLobbyLocked()

	for pid, handle := range r.clients {
		view := r.engine.ViewFor(pid)
		r.sendToHandle(handle, protocol.MsgGameSnapshot, "", protocol.GameSnapshotPayload{
			MatchID:        view.MatchID,
			Version:        view.Version,
			View:           view,
			Events:         append([]game.Event(nil), r.events...),
			DeadlineUnixMs: r.deadlineUnixMs,
		})
	}
	r.driveBotsLocked()
}

func (r *Room) applyPlayerCommandLocked(actor game.PlayerID, msgID string, cmd game.Command, handle *ClientHandle) {
	if r.engine == nil || r.status != protocol.RoomPlaying {
		r.sendErr(handle, msgID, "MATCH_FINISHED", "no running match", 0)
		return
	}
	snap := r.engine.Snapshot()
	if cmd.MatchID != snap.MatchID {
		r.sendErr(handle, msgID, "MATCH_MISMATCH", "command matchId mismatch", snap.Version)
		return
	}

	// Idempotency check BEFORE expectedVersion check (Section 9.4, I02).
	pHash := hashCmd(cmd)
	if cmd.CommandID != "" {
		k := idemKey{actorID: actor, commandID: cmd.CommandID}
		if entry, exists := r.idempotency[k]; exists {
			if entry.payloadHash != pHash {
				r.sendErr(handle, msgID, "COMMAND_ID_CONFLICT", "commandId reused with different payload", snap.Version)
				return
			}
			r.sendToHandle(handle, protocol.MsgAck, msgID, protocol.AckPayload{
				MessageID:       msgID,
				CommandID:       cmd.CommandID,
				Accepted:        true,
				Deduplicated:    true,
				AcceptedVersion: entry.version,
			})
			return
		}
	}

	upd, err := r.engine.Apply(actor, cmd)
	if err != nil {
		code := string(game.ErrorCodeOf(err))
		if code == "" {
			code = "INVALID_COMMAND"
		}
		r.sendErr(handle, msgID, code, err.Error(), snap.Version)
		return
	}

	r.events = append(r.events, upd.Events...)
	if cmd.CommandID != "" {
		r.idempotency[idemKey{actorID: actor, commandID: cmd.CommandID}] = idemEntry{
			payloadHash: pHash,
			version:     upd.Version,
		}
	}

	if r.engine.Snapshot().Status == game.MatchFinished {
		r.status = protocol.RoomFinished
		r.stopTimer()
	} else {
		r.scheduleTimerLocked()
	}

	if handle != nil {
		r.sendToHandle(handle, protocol.MsgAck, msgID, protocol.AckPayload{
			MessageID:       msgID,
			CommandID:       cmd.CommandID,
			Accepted:        true,
			AcceptedVersion: upd.Version,
		})
	}

	for pid, cl := range r.clients {
		view := r.engine.ViewFor(pid)
		r.sendToHandle(cl, protocol.MsgGameUpdate, "", protocol.GameUpdatePayload{
			MatchID:        upd.MatchID,
			Version:        upd.Version,
			FromEventSeq:   upd.FromEventSeq,
			ToEventSeq:     upd.ToEventSeq,
			Events:         append([]game.Event(nil), upd.Events...),
			View:           view,
			DeadlineUnixMs: r.deadlineUnixMs,
		})
	}

	if r.status == protocol.RoomFinished {
		r.broadcastLobbyLocked()
		return
	}
	r.driveBotsLocked()
}

func (r *Room) driveBotsLocked() {
	for steps := 0; steps < 64 && r.status == protocol.RoomPlaying && r.engine != nil; steps++ {
		snap := r.engine.Snapshot()
		actor := snap.Players[snap.TurnIndex].ID
		if snap.Pending != nil {
			actor = snap.Pending.ActorID
		}
		m := r.findMemberLocked(actor)
		if m == nil || !m.isBot {
			return
		}
		view := r.engine.ViewFor(actor)
		cmd, err := bot.ChooseAction(view, actor, m.botDifficulty, &r.botRNG, fmt.Sprintf("bot-%d-%d", snap.Version, steps))
		if err != nil {
			return
		}
		r.applyPlayerCommandLocked(actor, "", cmd, nil)
	}
}

func (r *Room) scheduleTimerLocked() {
	r.stopTimer()
	if r.engine == nil || r.status != protocol.RoomPlaying {
		return
	}
	snap := r.engine.Snapshot()
	dur := r.cfg.TurnTimeout
	reqID := ""
	if snap.Pending != nil && snap.Pending.Kind == game.PendingRescue {
		dur = r.cfg.RescueTimeout
		reqID = snap.Pending.RequestID
	} else if snap.Pending != nil {
		reqID = snap.Pending.RequestID
	}
	if dur <= 0 {
		return
	}

	r.timerGen++
	gen := r.timerGen
	matchID := snap.MatchID
	version := snap.Version
	r.deadlineUnixMs = time.Now().Add(dur).UnixMilli()

	r.activeTimer = time.AfterFunc(dur, func() {
		r.do(func(rm *Room) {
			rm.handleTimeoutLocked(matchID, version, reqID, gen)
		})
	})
}

func (r *Room) stopTimer() {
	if r.activeTimer != nil {
		r.activeTimer.Stop()
		r.activeTimer = nil
	}
	r.deadlineUnixMs = 0
}

func (r *Room) handleTimeoutLocked(matchID string, version uint64, reqID string, gen uint64) {
	// Stale timer guard (Section 9.3, I05).
	if r.engine == nil || r.status != protocol.RoomPlaying || gen != r.timerGen {
		return
	}
	snap := r.engine.Snapshot()
	if snap.MatchID != matchID || snap.Version != version {
		return
	}
	if snap.Pending != nil && snap.Pending.RequestID != reqID {
		return
	}
	actor := snap.Players[snap.TurnIndex].ID
	if snap.Pending != nil {
		actor = snap.Pending.ActorID
	}
	view := r.engine.ViewFor(actor)
	cmd, err := bot.ChooseTimeoutFallback(view, actor, fmt.Sprintf("timeout-%d-%d", version, gen))
	if err != nil {
		return
	}
	r.applyPlayerCommandLocked(actor, "", cmd, nil)
}

func (r *Room) handleLeaveLocked(pid game.PlayerID) {
	if cl, ok := r.clients[pid]; ok {
		if cl.Cancel != nil {
			cl.Cancel()
		}
		delete(r.clients, pid)
		close(cl.Send)
	}
	if r.status == protocol.RoomWaiting {
		for i, m := range r.members {
			if m.id == pid {
				r.members = append(r.members[:i], r.members[i+1:]...)
				break
			}
		}
		if len(r.members) == 0 {
			r.status = protocol.RoomClosed
			return
		}
		if r.hostID == pid {
			r.hostID = r.members[0].id
		}
		r.broadcastLobbyLocked()
	} else {
		if m := r.findMemberLocked(pid); m != nil {
			m.connected = false
		}
		r.broadcastLobbyLocked()
	}
}

func (r *Room) findMemberLocked(pid game.PlayerID) *memberState {
	for _, m := range r.members {
		if m.id == pid {
			return m
		}
	}
	return nil
}

func (r *Room) lobbyViewLocked() protocol.LobbyView {
	members := make([]protocol.LobbyMember, len(r.members))
	for i, m := range r.members {
		members[i] = protocol.LobbyMember{
			PlayerID:      m.id,
			Name:          m.name,
			AvatarKey:     m.avatarKey,
			Ready:         m.ready,
			Connected:     m.connected,
			IsHost:        m.id == r.hostID,
			IsBot:         m.isBot,
			BotDifficulty: string(m.botDifficulty),
		}
	}
	matchID := ""
	if r.engine != nil {
		matchID = r.engine.Snapshot().MatchID
	}
	return protocol.LobbyView{
		RoomCode:   r.code,
		Status:     r.status,
		HostID:     r.hostID,
		MaxPlayers: r.maxPlayers,
		MatchID:    matchID,
		Members:    members,
	}
}

func (r *Room) broadcastLobbyLocked() {
	lv := r.lobbyViewLocked()
	for _, cl := range r.clients {
		r.sendToHandle(cl, protocol.MsgLobbyUpdate, "", lv)
	}
}

func (r *Room) sendErr(handle *ClientHandle, msgID, code, message string, latestVersion uint64) {
	if handle == nil {
		return
	}
	r.sendToHandle(handle, protocol.MsgError, msgID, protocol.ErrorPayload{
		MessageID:     msgID,
		Code:          code,
		Message:       message,
		LatestVersion: latestVersion,
	})
}

func (r *Room) sendToHandle(handle *ClientHandle, t protocol.MsgType, msgID string, payload any) {
	if handle == nil {
		return
	}
	data, err := protocol.MarshalEnvelope(t, msgID, payload)
	if err != nil {
		return
	}
	select {
	case handle.Send <- data:
	default:
		// Slow client queue full -> disconnect slow client without blocking actor (Section 9.3, I06).
		if handle.Cancel != nil {
			handle.Cancel()
		}
	}
}

func hashCmd(cmd game.Command) string {
	b, _ := json.Marshal(struct {
		MatchID        string                      `json:"matchId"`
		Kind           game.CommandKind            `json:"kind"`
		Touch          *game.TouchPayload          `json:"touch,omitempty"`
		UseWine        *game.UseWinePayload        `json:"useWine,omitempty"`
		SelectTargets  *game.SelectTargetsPayload  `json:"selectTargets,omitempty"`
		AllocateDamage *game.AllocateDamagePayload `json:"allocateDamage,omitempty"`
		SelectCounter  *game.SelectCounterPayload  `json:"selectCounter,omitempty"`
		RescueWine     *game.RescueWinePayload     `json:"rescueWine,omitempty"`
		PassRescue     *game.PassRescuePayload     `json:"passRescue,omitempty"`
	}{
		MatchID:        cmd.MatchID,
		Kind:           cmd.Kind,
		Touch:          cmd.Touch,
		UseWine:        cmd.UseWine,
		SelectTargets:  cmd.SelectTargets,
		AllocateDamage: cmd.AllocateDamage,
		SelectCounter:  cmd.SelectCounter,
		RescueWine:     cmd.RescueWine,
		PassRescue:     cmd.PassRescue,
	})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
