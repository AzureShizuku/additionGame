package desktop

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"additiongame/internal/bot"
	"additiongame/internal/game"
	"additiongame/internal/protocol"
	"additiongame/internal/session"
	"additiongame/internal/storage"
)

// LocalPlayerInput describes a player seat configured on the LocalSetup screen.
type LocalPlayerInput struct {
	Name          string `json:"name"`
	AvatarKey     string `json:"avatarKey"` // "avatar_1" .. "avatar_4" (purely cosmetic, no gameplay effect)
	IsBot         bool   `json:"isBot"`
	BotDifficulty string `json:"botDifficulty,omitempty"` // "easy" | "normal"
}

// StartLocalRequest configures a new local hotseat / vs-AI match.
type StartLocalRequest struct {
	Players       []LocalPlayerInput `json:"players"`
	Seed          uint64             `json:"seed"`
	KeepSeatOrder bool               `json:"keepSeatOrder"`
}

// CreateRoomRequest connects to a room server and creates a new online room.
type CreateRoomRequest struct {
	ServerURL  string `json:"serverUrl"`
	Nickname   string `json:"nickname"`
	AvatarKey  string `json:"avatarKey"`
	MaxPlayers int    `json:"maxPlayers"`
}

// JoinRoomRequest connects to a room server and joins an existing online room.
type JoinRoomRequest struct {
	ServerURL string `json:"serverUrl"`
	RoomCode  string `json:"roomCode"`
	Nickname  string `json:"nickname"`
	AvatarKey string `json:"avatarKey"`
}

// OnlineRoomResult is returned when creating or joining a remote room.
type OnlineRoomResult struct {
	SessionID string             `json:"sessionId"`
	PlayerID  game.PlayerID      `json:"playerId"`
	Lobby     protocol.LobbyView `json:"lobby"`
}

// SessionView is returned by StartLocal and GetSession for initial load & resync.
type SessionView struct {
	Active         bool                `json:"active"`
	SessionID      string              `json:"sessionId,omitempty"`
	Mode           string              `json:"mode,omitempty"` // "local" | "remote"
	ActiveActorID  game.PlayerID       `json:"activeActorId,omitempty"`
	View           *game.GameView      `json:"view,omitempty"`
	Events         []game.Event        `json:"events,omitempty"`
	AvatarMap      map[string]string   `json:"avatarMap,omitempty"`
	BotPlayerIDs   []game.PlayerID     `json:"botPlayerIds,omitempty"`
	Lobby          *protocol.LobbyView `json:"lobby,omitempty"`
	DeadlineUnixMs int64               `json:"deadlineUnixMs,omitempty"`
}

// PreviewRequest requests a read-only touch preview from the authoritative engine.
type PreviewRequest struct {
	Source game.CounterRef `json:"source"`
	Target game.CounterRef `json:"target"`
}

// CommandResult reports command acceptance/rejection without duplicating the full authoritative snapshot.
type CommandResult struct {
	Accepted     bool   `json:"accepted"`
	Deduplicated bool   `json:"deduplicated"`
	Version      uint64 `json:"version"`
	ErrorCode    string `json:"errorCode,omitempty"`
	ErrorMessage string `json:"errorMessage,omitempty"`
}

// GameService is the Wails v3 service adapter bridging React UI and Go sessions (Section 7.1).
type GameService struct {
	mu        sync.Mutex
	emitter   func(eventName string, data any)
	store     *storage.Store
	local     *session.LocalSession
	remote    *session.RemoteSession
	unsub     func()
	avatarMap map[string]string
	seq       uint64
	settings  Settings
}

func NewGameService(emitter func(eventName string, data any)) *GameService {
	s, _ := loadSettingsFromDisk()
	return &GameService{
		emitter:  emitter,
		settings: s,
	}
}

func (s *GameService) SetStore(st *storage.Store) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.store = st
}

func (s *GameService) SetEmitter(emitter func(eventName string, data any)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emitter = emitter
}

func (s *GameService) teardownLocked() {
	if s.unsub != nil {
		s.unsub()
		s.unsub = nil
	}
	if s.local != nil {
		s.local.Close()
		s.local = nil
	}
	if s.remote != nil {
		s.remote.Close()
		s.remote = nil
	}
	s.avatarMap = nil
}

// StartLocal starts a new 2-4 player local hotseat or vs-AI match and returns the initial SessionView.
func (s *GameService) StartLocal(req StartLocalRequest) (SessionView, error) {
	if len(req.Players) < 2 || len(req.Players) > 4 {
		return SessionView{}, fmt.Errorf("player count must be between 2 and 4")
	}

	s.mu.Lock()
	s.teardownLocked()

	s.seq++
	nowMs := time.Now().UnixMilli()
	sessionID := fmt.Sprintf("local-%d-%d", nowMs, s.seq)
	matchID := fmt.Sprintf("match-%d-%d", nowMs, s.seq)
	st := s.store
	s.mu.Unlock()

	seed := req.Seed
	if seed == 0 {
		seed = uint64(time.Now().UnixNano())
	}

	players := make([]game.PlayerConfig, len(req.Players))
	avatarMap := make(map[string]string, len(req.Players))
	bots := make(map[game.PlayerID]bot.Difficulty)
	for i, p := range req.Players {
		pid := game.PlayerID(fmt.Sprintf("p%d", i+1))
		name := strings.TrimSpace(p.Name)
		if name == "" {
			if p.IsBot {
				name = fmt.Sprintf("AI %d", i+1)
			} else {
				name = fmt.Sprintf("玩家 %d", i+1)
			}
		}
		if len([]rune(name)) > 24 {
			name = string([]rune(name)[:24])
		}
		avatar := p.AvatarKey
		if avatar == "" {
			avatar = fmt.Sprintf("avatar_%d", (i%4)+1)
		}
		players[i] = game.PlayerConfig{
			ID:          pid,
			Name:        name,
			CharacterID: "default",
		}
		avatarMap[string(pid)] = avatar
		if p.IsBot {
			diff := bot.Difficulty(p.BotDifficulty)
			if diff != bot.DifficultyEasy && diff != bot.DifficultyNormal {
				diff = bot.DifficultyNormal
			}
			bots[pid] = diff
		}
	}

	ls, err := session.NewLocalSession(sessionID, game.MatchConfig{
		MatchID:       matchID,
		Players:       players,
		KeepSeatOrder: req.KeepSeatOrder,
	}, seed)
	if err != nil {
		return SessionView{}, err
	}

	if st != nil {
		_ = st.CreateMatch("local", seed, ls.Snapshot(), ls.Events())
		ls.SetRecorder(func(actor game.PlayerID, cmd game.Command, evs []game.Event, next game.GameState) {
			_ = st.RecordTurn(actor, cmd, evs, next)
		})
	}

	unsub := ls.Subscribe(func(upd session.SessionUpdate) {
		s.mu.Lock()
		em := s.emitter
		s.mu.Unlock()
		if em != nil {
			em("game:update", upd)
		}
	})

	s.mu.Lock()
	s.local = ls
	s.avatarMap = avatarMap
	s.unsub = unsub
	s.mu.Unlock()

	if len(bots) > 0 {
		ls.ConfigureBots(bots)
	}

	view := ls.View()
	return SessionView{
		Active:         true,
		SessionID:      ls.SessionID(),
		Mode:           "local",
		ActiveActorID:  ls.ActiveActorID(),
		View:           &view,
		Events:         ls.Events(),
		AvatarMap:      cloneStringMap(avatarMap),
		BotPlayerIDs:   ls.BotIDs(),
		DeadlineUnixMs: ls.DeadlineUnixMs(),
	}, nil
}

// CreateRoom creates an online room on the specified addition-server and connects via Go WS client.
func (s *GameService) CreateRoom(req CreateRoomRequest) (OnlineRoomResult, error) {
	s.mu.Lock()
	s.teardownLocked()
	s.seq++
	sid := fmt.Sprintf("remote-%d", s.seq)
	s.mu.Unlock()

	cb := s.remoteCallbacks()
	rs, err := session.CreateRemoteRoom(sid, req.ServerURL, req.Nickname, req.AvatarKey, req.MaxPlayers, cb)
	if err != nil {
		return OnlineRoomResult{}, err
	}

	s.mu.Lock()
	s.remote = rs
	s.mu.Unlock()

	return OnlineRoomResult{
		SessionID: sid,
		PlayerID:  rs.PlayerID(),
		Lobby:     rs.Lobby(),
	}, nil
}

// JoinRoom joins an existing online room by room code and connects via Go WS client.
func (s *GameService) JoinRoom(req JoinRoomRequest) (OnlineRoomResult, error) {
	s.mu.Lock()
	s.teardownLocked()
	s.seq++
	sid := fmt.Sprintf("remote-%d", s.seq)
	s.mu.Unlock()

	cb := s.remoteCallbacks()
	rs, err := session.JoinRemoteRoom(sid, req.ServerURL, req.RoomCode, req.Nickname, req.AvatarKey, cb)
	if err != nil {
		return OnlineRoomResult{}, err
	}

	s.mu.Lock()
	s.remote = rs
	s.mu.Unlock()

	return OnlineRoomResult{
		SessionID: sid,
		PlayerID:  rs.PlayerID(),
		Lobby:     rs.Lobby(),
	}, nil
}

func (s *GameService) SetReady(ready bool) error {
	s.mu.Lock()
	rs := s.remote
	s.mu.Unlock()
	if rs == nil {
		return fmt.Errorf("not in an online room")
	}
	return rs.SetReady(ready)
}

func (s *GameService) StartMatch() error {
	s.mu.Lock()
	rs := s.remote
	s.mu.Unlock()
	if rs == nil {
		return fmt.Errorf("not in an online room")
	}
	return rs.StartMatch()
}

func (s *GameService) remoteCallbacks() session.RemoteCallbacks {
	return session.RemoteCallbacks{
		OnLobbyUpdate: func(lv protocol.LobbyView) {
			s.mu.Lock()
			em := s.emitter
			s.mu.Unlock()
			if em != nil {
				em("lobby:update", lv)
			}
		},
		OnGameUpdate: func(upd session.SessionUpdate) {
			s.mu.Lock()
			em := s.emitter
			s.mu.Unlock()
			if em != nil {
				em("game:update", upd)
			}
		},
		OnConnection: func(cs session.ConnectionState) {
			s.mu.Lock()
			em := s.emitter
			s.mu.Unlock()
			if em != nil {
				em("connection:update", cs)
			}
		},
	}
}

// GetSession returns the current active session state for initial load or resync.
func (s *GameService) GetSession() (SessionView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.local != nil {
		view := s.local.View()
		return SessionView{
			Active:         true,
			SessionID:      s.local.SessionID(),
			Mode:           "local",
			ActiveActorID:  s.local.ActiveActorID(),
			View:           &view,
			Events:         s.local.Events(),
			AvatarMap:      cloneStringMap(s.avatarMap),
			BotPlayerIDs:   s.local.BotIDs(),
			DeadlineUnixMs: s.local.DeadlineUnixMs(),
		}, nil
	}
	if s.remote != nil {
		lv := s.remote.Lobby()
		return SessionView{
			Active:        true,
			SessionID:     s.remote.SessionID(),
			Mode:          "remote",
			ActiveActorID: s.remote.PlayerID(),
			View:          s.remote.View(),
			Events:        s.remote.Events(),
			Lobby:         &lv,
		}, nil
	}
	return SessionView{Active: false}, nil
}

// GetSnapshot returns the latest authoritative GameView.
func (s *GameService) GetSnapshot() (game.GameView, error) {
	s.mu.Lock()
	ls := s.local
	rs := s.remote
	s.mu.Unlock()
	if ls != nil {
		return ls.View(), nil
	}
	if rs != nil && rs.View() != nil {
		return *rs.View(), nil
	}
	return game.GameView{}, fmt.Errorf("no active session")
}

// SubmitCommand submits a player command to the active session (local or remote).
func (s *GameService) SubmitCommand(req game.Command) (CommandResult, error) {
	s.mu.Lock()
	ls := s.local
	rs := s.remote
	s.mu.Unlock()

	if ls != nil {
		upd, dedup, err := ls.SubmitCommand(req)
		if err != nil {
			latestVer := ls.View().Version
			code := string(game.ErrorCodeOf(err))
			if code == "" {
				code = "INVALID_COMMAND"
			}
			return CommandResult{
				Accepted:     false,
				Version:      latestVer,
				ErrorCode:    code,
				ErrorMessage: err.Error(),
			}, nil
		}
		return CommandResult{
			Accepted:     true,
			Deduplicated: dedup,
			Version:      upd.Version,
		}, nil
	}

	if rs != nil {
		if err := rs.SubmitCommand(req); err != nil {
			return CommandResult{
				Accepted:     false,
				ErrorCode:    "NETWORK_ERROR",
				ErrorMessage: err.Error(),
			}, nil
		}
		return CommandResult{
			Accepted: true,
			Version:  req.ExpectedVersion,
		}, nil
	}

	return CommandResult{
		Accepted:     false,
		ErrorCode:    "NO_ACTIVE_SESSION",
		ErrorMessage: "当前没有进行中的对局",
	}, nil
}

// PreviewTouch computes a read-only touch preview.
func (s *GameService) PreviewTouch(req PreviewRequest) (game.TouchPreview, error) {
	s.mu.Lock()
	ls := s.local
	rs := s.remote
	s.mu.Unlock()
	if ls != nil {
		return ls.PreviewTouch(req.Source, req.Target)
	}
	if rs != nil {
		return rs.PreviewTouch(req.Source, req.Target)
	}
	return game.TouchPreview{}, fmt.Errorf("no active session")
}

// LeaveSession tears down the current local or remote session cleanly.
func (s *GameService) LeaveSession() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.teardownLocked()
	return nil
}

func (s *GameService) GetSettings() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings, nil
}

func (s *GameService) SaveSettings(req Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = req
	return saveSettingsToDisk(req)
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
