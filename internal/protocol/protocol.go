package protocol

import (
	"encoding/json"

	"additiongame/internal/game"
)

const ProtocolVersion = 1

type MsgType string

const (
	// Client -> Server
	MsgHello       MsgType = "HELLO"
	MsgSetReady    MsgType = "SET_READY"
	MsgStartMatch  MsgType = "START_MATCH"
	MsgLeaveRoom   MsgType = "LEAVE_ROOM"
	MsgRematch     MsgType = "REMATCH"
	MsgCommand     MsgType = "COMMAND"
	MsgGetSnapshot MsgType = "GET_SNAPSHOT"

	// Server -> Client
	MsgWelcome      MsgType = "WELCOME"
	MsgLobbyUpdate  MsgType = "LOBBY_UPDATE"
	MsgGameSnapshot MsgType = "GAME_SNAPSHOT"
	MsgGameUpdate   MsgType = "GAME_UPDATE"
	MsgAck          MsgType = "ACK"
	MsgError        MsgType = "ERROR"
)

type RoomStatus string

const (
	RoomWaiting  RoomStatus = "WAITING"
	RoomPlaying  RoomStatus = "PLAYING"
	RoomFinished RoomStatus = "FINISHED"
	RoomClosed   RoomStatus = "CLOSED"
)

// Envelope is the unified WebSocket JSON envelope (Section 9.4).
type Envelope struct {
	Type            MsgType         `json:"type"`
	ProtocolVersion int             `json:"protocolVersion"`
	MessageID       string          `json:"messageId,omitempty"`
	Payload         json.RawMessage `json:"payload,omitempty"`
}

func MarshalEnvelope(t MsgType, msgID string, payload any) ([]byte, error) {
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		raw = b
	}
	return json.Marshal(Envelope{
		Type:            t,
		ProtocolVersion: ProtocolVersion,
		MessageID:       msgID,
		Payload:         raw,
	})
}

type CreateRoomRequest struct {
	Nickname   string `json:"nickname"`
	AvatarKey  string `json:"avatarKey,omitempty"`
	MaxPlayers int    `json:"maxPlayers,omitempty"`
}

type CreateRoomResponse struct {
	RoomCode string        `json:"roomCode"`
	PlayerID game.PlayerID `json:"playerId"`
	Token    string        `json:"token"`
	Lobby    LobbyView     `json:"lobby"`
}

type JoinRoomRequest struct {
	Nickname  string `json:"nickname"`
	AvatarKey string `json:"avatarKey,omitempty"`
}

type JoinRoomResponse struct {
	RoomCode string        `json:"roomCode"`
	PlayerID game.PlayerID `json:"playerId"`
	Token    string        `json:"token"`
	Lobby    LobbyView     `json:"lobby"`
}

type LobbyMember struct {
	PlayerID      game.PlayerID `json:"playerId"`
	Name          string        `json:"name"`
	AvatarKey     string        `json:"avatarKey"`
	Ready         bool          `json:"ready"`
	Connected     bool          `json:"connected"`
	IsHost        bool          `json:"isHost"`
	IsBot         bool          `json:"isBot"`
	BotDifficulty string        `json:"botDifficulty,omitempty"`
}

type LobbyView struct {
	RoomCode   string        `json:"roomCode"`
	Status     RoomStatus    `json:"status"`
	HostID     game.PlayerID `json:"hostId"`
	MaxPlayers int           `json:"maxPlayers"`
	MatchID    string        `json:"matchId,omitempty"`
	Members    []LobbyMember `json:"members"`
}

type HelloPayload struct {
	ProtocolVersion int    `json:"protocolVersion"`
	RuleVersion     string `json:"ruleVersion"`
	LastMatchID     string `json:"lastMatchId,omitempty"`
	LastVersion     uint64 `json:"lastVersion,omitempty"`
	LastEventSeq    uint64 `json:"lastEventSeq,omitempty"`
}

type WelcomePayload struct {
	RoomCode    string        `json:"roomCode"`
	PlayerID    game.PlayerID `json:"playerId"`
	RuleVersion string        `json:"ruleVersion"`
	Lobby       LobbyView     `json:"lobby"`
}

type SetReadyPayload struct {
	Ready bool `json:"ready"`
}

type GameSnapshotPayload struct {
	MatchID        string        `json:"matchId"`
	Version        uint64        `json:"version"`
	View           game.GameView `json:"view"`
	Events         []game.Event  `json:"events"`
	DeadlineUnixMs int64         `json:"deadlineUnixMs,omitempty"`
}

type GameUpdatePayload struct {
	MatchID        string        `json:"matchId"`
	Version        uint64        `json:"version"`
	FromEventSeq   uint64        `json:"fromEventSeq"`
	ToEventSeq     uint64        `json:"toEventSeq"`
	Events         []game.Event  `json:"events"`
	View           game.GameView `json:"view"`
	DeadlineUnixMs int64         `json:"deadlineUnixMs,omitempty"`
}

type AckPayload struct {
	MessageID       string `json:"messageId,omitempty"`
	CommandID       string `json:"commandId,omitempty"`
	Accepted        bool   `json:"accepted"`
	Deduplicated    bool   `json:"deduplicated,omitempty"`
	AcceptedVersion uint64 `json:"acceptedVersion"`
}

type ErrorPayload struct {
	MessageID     string `json:"messageId,omitempty"`
	Code          string `json:"code"`
	Message       string `json:"message"`
	LatestVersion uint64 `json:"latestVersion,omitempty"`
}
