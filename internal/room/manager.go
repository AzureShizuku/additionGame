package room

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"unicode"

	"additiongame/internal/game"
	"additiongame/internal/protocol"
)

const roomCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

type tokenBinding struct {
	RoomCode string
	PlayerID game.PlayerID
}

// Manager coordinates room creation, joining, and Bearer token authentication without serializing room turns.
type Manager struct {
	mu       sync.RWMutex
	maxRooms int
	cfg      Config
	rooms    map[string]*Room
	tokens   map[string]tokenBinding
	pidSeq   uint64
}

func NewManager(maxRooms int, cfg Config) *Manager {
	if maxRooms <= 0 {
		maxRooms = 100
	}
	return &Manager{
		maxRooms: maxRooms,
		cfg:      cfg,
		rooms:    make(map[string]*Room),
		tokens:   make(map[string]tokenBinding),
	}
}

func sanitizeNickname(raw string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	out := []rune(b.String())
	if len(out) > 24 {
		out = out[:24]
	}
	if len(out) == 0 {
		return "玩家"
	}
	return string(out)
}

func generateRoomCode() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	out := make([]byte, 8)
	for i, b := range buf {
		out[i] = roomCodeAlphabet[int(b)%len(roomCodeAlphabet)]
	}
	return string(out), nil
}

func generateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (m *Manager) CreateRoom(req protocol.CreateRoomRequest) (protocol.CreateRoomResponse, string, error) {
	m.mu.Lock()
	if len(m.rooms) >= m.maxRooms {
		m.mu.Unlock()
		return protocol.CreateRoomResponse{}, "ROOM_FULL", fmt.Errorf("server room capacity (%d) reached", m.maxRooms)
	}

	var code string
	for attempt := 0; attempt < 16; attempt++ {
		c, err := generateRoomCode()
		if err != nil {
			m.mu.Unlock()
			return protocol.CreateRoomResponse{}, "INVALID_COMMAND", err
		}
		if _, exists := m.rooms[c]; !exists {
			code = c
			break
		}
	}
	if code == "" {
		m.mu.Unlock()
		return protocol.CreateRoomResponse{}, "INVALID_COMMAND", fmt.Errorf("failed to allocate unique room code")
	}

	tok, err := generateToken()
	if err != nil {
		m.mu.Unlock()
		return protocol.CreateRoomResponse{}, "INVALID_COMMAND", err
	}

	m.pidSeq++
	pid := game.PlayerID(fmt.Sprintf("u%d", m.pidSeq))
	rm := newRoom(code, req.MaxPlayers, m.cfg, m.removeRoom)
	m.rooms[code] = rm
	m.tokens[tok] = tokenBinding{RoomCode: code, PlayerID: pid}
	m.mu.Unlock()

	avatar := req.AvatarKey
	if avatar == "" {
		avatar = "avatar_1"
	}
	lobby, errCode, err := rm.AddMember(pid, sanitizeNickname(req.Nickname), avatar, tok)
	if err != nil {
		rm.Close()
		return protocol.CreateRoomResponse{}, errCode, err
	}

	return protocol.CreateRoomResponse{
		RoomCode: code,
		PlayerID: pid,
		Token:    tok,
		Lobby:    lobby,
	}, "", nil
}

func (m *Manager) JoinRoom(code string, req protocol.JoinRoomRequest) (protocol.JoinRoomResponse, string, error) {
	norm := strings.ToUpper(strings.TrimSpace(code))
	m.mu.Lock()
	rm, ok := m.rooms[norm]
	if !ok {
		m.mu.Unlock()
		return protocol.JoinRoomResponse{}, "ROOM_NOT_FOUND", fmt.Errorf("room %q not found", norm)
	}
	tok, err := generateToken()
	if err != nil {
		m.mu.Unlock()
		return protocol.JoinRoomResponse{}, "INVALID_COMMAND", err
	}
	m.pidSeq++
	pid := game.PlayerID(fmt.Sprintf("u%d", m.pidSeq))
	m.tokens[tok] = tokenBinding{RoomCode: norm, PlayerID: pid}
	m.mu.Unlock()

	avatar := req.AvatarKey
	if avatar == "" {
		avatar = fmt.Sprintf("avatar_%d", (m.pidSeq%4)+1)
	}
	lobby, errCode, err := rm.AddMember(pid, sanitizeNickname(req.Nickname), avatar, tok)
	if err != nil {
		m.mu.Lock()
		delete(m.tokens, tok)
		m.mu.Unlock()
		return protocol.JoinRoomResponse{}, errCode, err
	}

	return protocol.JoinRoomResponse{
		RoomCode: norm,
		PlayerID: pid,
		Token:    tok,
		Lobby:    lobby,
	}, "", nil
}

// Authenticate resolves a Bearer token to its Room and PlayerID.
func (m *Manager) Authenticate(token string) (*Room, game.PlayerID, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	b, ok := m.tokens[token]
	if !ok {
		return nil, "", false
	}
	rm, ok := m.rooms[b.RoomCode]
	if !ok {
		return nil, "", false
	}
	return rm, b.PlayerID, true
}

func (m *Manager) removeRoom(code string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.rooms, code)
	for tok, b := range m.tokens {
		if b.RoomCode == code {
			delete(m.tokens, tok)
		}
	}
}

func (m *Manager) CloseAll() {
	m.mu.RLock()
	list := make([]*Room, 0, len(m.rooms))
	for _, rm := range m.rooms {
		list = append(list, rm)
	}
	m.mu.RUnlock()
	for _, rm := range list {
		rm.Close()
	}
}
