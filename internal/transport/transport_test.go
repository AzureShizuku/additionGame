package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"additiongame/internal/game"
	"additiongame/internal/protocol"
	"additiongame/internal/room"

	"github.com/coder/websocket"
)

func postJSON(t *testing.T, url string, body any, dst any) int {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("POST %s failed: %v", url, err)
	}
	defer resp.Body.Close()
	if dst != nil {
		_ = json.NewDecoder(resp.Body).Decode(dst)
	}
	return resp.StatusCode
}

func dialWS(t *testing.T, baseURL, token string) *websocket.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(baseURL, "http") + "/api/v1/ws"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Authorization": []string{"Bearer " + token},
		},
	})
	if err != nil {
		t.Fatalf("WS dial failed: %v", err)
	}
	return conn
}

func sendEnv(t *testing.T, conn *websocket.Conn, typ protocol.MsgType, msgID string, payload any) {
	t.Helper()
	data, err := protocol.MarshalEnvelope(typ, msgID, payload)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
		t.Fatalf("ws write failed: %v", err)
	}
}

func readUntilType(t *testing.T, conn *websocket.Conn, want protocol.MsgType) protocol.Envelope {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, data, err := conn.Read(ctx)
		cancel()
		if err != nil {
			t.Fatalf("ws read waiting for %s failed: %v", want, err)
		}
		var env protocol.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			t.Fatalf("unmarshal envelope failed: %v", err)
		}
		if env.Type == want {
			return env
		}
	}
	t.Fatalf("timed out waiting for %s", want)
	return protocol.Envelope{}
}

// I01, I02, I04, I07: Full two-client online match over HTTP + WS, idempotency, reconnect mid-match, unauthorized rejection.
func TestOnlineMatch_IdempotencyReconnectAndAuth(t *testing.T) {
	mgr := room.NewManager(10, room.Config{
		TurnTimeout:   10 * time.Second,
		RescueTimeout: 5 * time.Second,
		SeedOverride:  4242,
	})
	defer mgr.CloseAll()

	ts := httptest.NewServer(NewServer(mgr))
	defer ts.Close()

	// I07: Missing or invalid token rejected with 401.
	resp, err := http.Get(ts.URL + "/api/v1/ws")
	if err != nil {
		t.Fatalf("GET /api/v1/ws failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized without token, got %d", resp.StatusCode)
	}

	// Create room (Host = A) & Join room (Guest = B).
	var created protocol.CreateRoomResponse
	if st := postJSON(t, ts.URL+"/api/v1/rooms", protocol.CreateRoomRequest{Nickname: "Alice", MaxPlayers: 2}, &created); st != http.StatusCreated {
		t.Fatalf("create room status=%d", st)
	}
	var joined protocol.JoinRoomResponse
	if st := postJSON(t, ts.URL+"/api/v1/rooms/"+created.RoomCode+"/join", protocol.JoinRoomRequest{Nickname: "Bob"}, &joined); st != http.StatusOK {
		t.Fatalf("join room status=%d", st)
	}

	connA := dialWS(t, ts.URL, created.Token)
	defer connA.Close(websocket.StatusNormalClosure, "")
	connB := dialWS(t, ts.URL, joined.Token)
	defer connB.Close(websocket.StatusNormalClosure, "")

	sendEnv(t, connA, protocol.MsgHello, "h1", protocol.HelloPayload{ProtocolVersion: 1, RuleVersion: game.RuleVersion})
	_ = readUntilType(t, connA, protocol.MsgWelcome)
	sendEnv(t, connB, protocol.MsgHello, "h2", protocol.HelloPayload{ProtocolVersion: 1, RuleVersion: game.RuleVersion})
	_ = readUntilType(t, connB, protocol.MsgWelcome)

	// Both ready, host starts match.
	sendEnv(t, connA, protocol.MsgSetReady, "r1", protocol.SetReadyPayload{Ready: true})
	sendEnv(t, connB, protocol.MsgSetReady, "r2", protocol.SetReadyPayload{Ready: true})
	time.Sleep(30 * time.Millisecond)
	sendEnv(t, connA, protocol.MsgStartMatch, "s1", nil)

	snapEnvA := readUntilType(t, connA, protocol.MsgGameSnapshot)
	var snapA protocol.GameSnapshotPayload
	_ = json.Unmarshal(snapEnvA.Payload, &snapA)
	_ = readUntilType(t, connB, protocol.MsgGameSnapshot)

	if snapA.View.CurrentPlayerID != created.PlayerID {
		t.Fatalf("expected host %s first with KeepSeatOrder, got %s", created.PlayerID, snapA.View.CurrentPlayerID)
	}

	// I07: Bob tries to act during Alice's turn -> ERROR NOT_YOUR_TURN.
	sendEnv(t, connB, protocol.MsgCommand, "bad1", game.Command{
		CommandID:       "bob-illegal",
		MatchID:         snapA.MatchID,
		ExpectedVersion: 0,
		Kind:            game.CmdTouch,
		Touch: &game.TouchPayload{
			Source: game.CounterRef{PlayerID: joined.PlayerID, Index: 0},
			Target: game.CounterRef{PlayerID: created.PlayerID, Index: 0},
		},
	})
	errEnv := readUntilType(t, connB, protocol.MsgError)
	var errPayload protocol.ErrorPayload
	_ = json.Unmarshal(errEnv.Payload, &errPayload)
	if errPayload.Code != string(game.ErrNotYourTurn) {
		t.Fatalf("expected NOT_YOUR_TURN, got %+v", errPayload)
	}

	// Alice submits valid TOUCH (1+1=2).
	touchCmd := game.Command{
		CommandID:       "alice-cmd-1",
		MatchID:         snapA.MatchID,
		ExpectedVersion: 0,
		Kind:            game.CmdTouch,
		Touch: &game.TouchPayload{
			Source: game.CounterRef{PlayerID: created.PlayerID, Index: 0},
			Target: game.CounterRef{PlayerID: joined.PlayerID, Index: 0},
		},
	}
	sendEnv(t, connA, protocol.MsgCommand, "m1", touchCmd)
	ackEnv := readUntilType(t, connA, protocol.MsgAck)
	var ack1 protocol.AckPayload
	_ = json.Unmarshal(ackEnv.Payload, &ack1)
	if !ack1.Accepted || ack1.AcceptedVersion != 1 || ack1.Deduplicated {
		t.Fatalf("unexpected first ACK: %+v", ack1)
	}
	_ = readUntilType(t, connA, protocol.MsgGameUpdate)
	_ = readUntilType(t, connB, protocol.MsgGameUpdate)

	// I02: Resend identical commandId -> deduplicated ACK at version 1, no duplicate update!
	sendEnv(t, connA, protocol.MsgCommand, "m1-dup", touchCmd)
	ackDupEnv := readUntilType(t, connA, protocol.MsgAck)
	var ackDup protocol.AckPayload
	_ = json.Unmarshal(ackDupEnv.Payload, &ackDup)
	if !ackDup.Accepted || !ackDup.Deduplicated || ackDup.AcceptedVersion != 1 {
		t.Fatalf("expected deduplicated ACK at version 1, got %+v", ackDup)
	}

	// I02b: Reuse same commandId with different payload -> COMMAND_ID_CONFLICT.
	conflict := touchCmd
	conflict.Touch = &game.TouchPayload{
		Source: game.CounterRef{PlayerID: created.PlayerID, Index: 1},
		Target: game.CounterRef{PlayerID: joined.PlayerID, Index: 1},
	}
	sendEnv(t, connA, protocol.MsgCommand, "m1-conflict", conflict)
	confEnv := readUntilType(t, connA, protocol.MsgError)
	var confErr protocol.ErrorPayload
	_ = json.Unmarshal(confEnv.Payload, &confErr)
	if confErr.Code != "COMMAND_ID_CONFLICT" {
		t.Fatalf("expected COMMAND_ID_CONFLICT, got %+v", confErr)
	}

	// I04: Bob disconnects and reconnects with same Bearer token -> receives authoritative GAME_SNAPSHOT at version 1!
	_ = connB.Close(websocket.StatusGoingAway, "simulating drop")
	connB2 := dialWS(t, ts.URL, joined.Token)
	defer connB2.Close(websocket.StatusNormalClosure, "")
	sendEnv(t, connB2, protocol.MsgHello, "h-reconn", protocol.HelloPayload{
		ProtocolVersion: 1,
		RuleVersion:     game.RuleVersion,
		LastMatchID:     snapA.MatchID,
		LastVersion:     0,
	})
	reconnSnapEnv := readUntilType(t, connB2, protocol.MsgGameSnapshot)
	var reconnSnap protocol.GameSnapshotPayload
	_ = json.Unmarshal(reconnSnapEnv.Payload, &reconnSnap)
	if reconnSnap.Version != 1 || reconnSnap.View.Players[0].Counters[0].Value != 2 {
		t.Fatalf("reconnected snapshot mismatch: ver=%d players=%+v", reconnSnap.Version, reconnSnap.View.Players)
	}
}

// I05: Server timeout automatically executes legal fallback action and advances version.
func TestRoomTimeout_AutoLegalAction(t *testing.T) {
	mgr := room.NewManager(10, room.Config{
		TurnTimeout:   80 * time.Millisecond,
		RescueTimeout: 80 * time.Millisecond,
		SeedOverride:  99,
	})
	defer mgr.CloseAll()

	ts := httptest.NewServer(NewServer(mgr))
	defer ts.Close()

	var created protocol.CreateRoomResponse
	_ = postJSON(t, ts.URL+"/api/v1/rooms", protocol.CreateRoomRequest{Nickname: "Host", MaxPlayers: 2}, &created)
	var joined protocol.JoinRoomResponse
	_ = postJSON(t, ts.URL+"/api/v1/rooms/"+created.RoomCode+"/join", protocol.JoinRoomRequest{Nickname: "Guest"}, &joined)

	connA := dialWS(t, ts.URL, created.Token)
	defer connA.Close(websocket.StatusNormalClosure, "")
	connB := dialWS(t, ts.URL, joined.Token)
	defer connB.Close(websocket.StatusNormalClosure, "")

	sendEnv(t, connA, protocol.MsgHello, "h1", protocol.HelloPayload{ProtocolVersion: 1, RuleVersion: game.RuleVersion})
	_ = readUntilType(t, connA, protocol.MsgWelcome)
	sendEnv(t, connB, protocol.MsgHello, "h2", protocol.HelloPayload{ProtocolVersion: 1, RuleVersion: game.RuleVersion})
	_ = readUntilType(t, connB, protocol.MsgWelcome)

	sendEnv(t, connA, protocol.MsgSetReady, "r1", protocol.SetReadyPayload{Ready: true})
	sendEnv(t, connB, protocol.MsgSetReady, "r2", protocol.SetReadyPayload{Ready: true})
	time.Sleep(20 * time.Millisecond)
	sendEnv(t, connA, protocol.MsgStartMatch, "s1", nil)
	_ = readUntilType(t, connA, protocol.MsgGameSnapshot)

	// Without sending any command, timeout fires and automatically executes a legal touch (version 1).
	updEnv := readUntilType(t, connA, protocol.MsgGameUpdate)
	var upd protocol.GameUpdatePayload
	_ = json.Unmarshal(updEnv.Payload, &upd)
	if upd.Version < 1 {
		t.Fatalf("expected timeout to advance version >= 1, got %d", upd.Version)
	}
}
