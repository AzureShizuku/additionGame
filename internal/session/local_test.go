package session

import (
	"testing"
	"time"

	"additiongame/internal/game"
)

func TestLocalSession_IdempotencyAndNotifications(t *testing.T) {
	sess, err := NewLocalSession("sess-1", game.MatchConfig{
		MatchID:       "m-local-1",
		KeepSeatOrder: true,
		Players: []game.PlayerConfig{
			{ID: "p1", Name: "玩家一"},
			{ID: "p2", Name: "玩家二"},
		},
	}, 101)
	if err != nil {
		t.Fatalf("NewLocalSession failed: %v", err)
	}

	if sess.ActiveActorID() != "p1" {
		t.Fatalf("expected active actor p1, got %s", sess.ActiveActorID())
	}

	var received []SessionUpdate
	unsub := sess.Subscribe(func(u SessionUpdate) {
		received = append(received, u)
	})
	defer unsub()

	cmd := game.Command{
		CommandID:       "cmd-1",
		MatchID:         "m-local-1",
		ExpectedVersion: 0,
		Kind:            game.CmdTouch,
		Touch: &game.TouchPayload{
			Source: game.CounterRef{PlayerID: "p1", Index: 0},
			Target: game.CounterRef{PlayerID: "p2", Index: 0},
		},
	}

	upd1, dup1, err := sess.SubmitCommand(cmd)
	if err != nil || dup1 {
		t.Fatalf("first submit failed: dup=%v err=%v", dup1, err)
	}
	if upd1.Version != 1 || len(received) != 1 {
		t.Fatalf("expected version 1 and 1 notification, got ver=%d notif=%d", upd1.Version, len(received))
	}

	// Duplicate commandId with identical payload returns cached Update without re-executing or re-notifying.
	upd2, dup2, err := sess.SubmitCommand(cmd)
	if err != nil || !dup2 {
		t.Fatalf("expected idempotent hit, got dup=%v err=%v", dup2, err)
	}
	if upd2.Version != 1 || len(received) != 1 {
		t.Fatalf("idempotent retry must not re-broadcast or bump version")
	}

	// Reusing same commandId with different payload returns COMMAND_ID_CONFLICT.
	conflictCmd := cmd
	conflictCmd.Touch = &game.TouchPayload{
		Source: game.CounterRef{PlayerID: "p1", Index: 1},
		Target: game.CounterRef{PlayerID: "p2", Index: 1},
	}
	if _, _, err := sess.SubmitCommand(conflictCmd); game.ErrorCodeOf(err) != ErrCommandIDConflict {
		t.Fatalf("expected COMMAND_ID_CONFLICT, got %v", err)
	}
	sess.Close()
}

func TestLocalSession_TimeoutAutoAdvances(t *testing.T) {
	sess, err := NewLocalSession("sess-to", game.MatchConfig{
		MatchID:       "m-timeout",
		KeepSeatOrder: true,
		Players: []game.PlayerConfig{
			{ID: "p1", Name: "P1"},
			{ID: "p2", Name: "P2"},
		},
	}, 42)
	if err != nil {
		t.Fatalf("NewLocalSession failed: %v", err)
	}
	defer sess.Close()

	gotUpdate := make(chan SessionUpdate, 4)
	sess.Subscribe(func(u SessionUpdate) {
		gotUpdate <- u
	})

	sess.SetTimeouts(60*time.Millisecond, 60*time.Millisecond)
	if sess.DeadlineUnixMs() == 0 {
		t.Fatalf("expected non-zero deadlineUnixMs")
	}

	select {
	case upd := <-gotUpdate:
		if upd.Version < 1 || upd.DeadlineUnixMs == 0 {
			t.Fatalf("expected timeout update with version >= 1 and next deadline, got %+v", upd)
		}
	case <-time.After(1 * time.Second):
		t.Fatalf("timed out waiting for LocalSession automatic timeout action")
	}
}
