package desktop

import (
	"testing"

	"additiongame/internal/game"
	"additiongame/internal/session"
)

func TestGameService_LocalMatchLifecycle(t *testing.T) {
	var updates []session.SessionUpdate
	svc := NewGameService(func(eventName string, data any) {
		if eventName == "game:update" {
			if u, ok := data.(session.SessionUpdate); ok {
				updates = append(updates, u)
			}
		}
	})

	sv, err := svc.StartLocal(StartLocalRequest{
		Players: []LocalPlayerInput{
			{Name: "爱丽丝", AvatarKey: "avatar_1"},
			{Name: "鲍勃", AvatarKey: "avatar_2"},
		},
		Seed:          777,
		KeepSeatOrder: true,
	})
	if err != nil {
		t.Fatalf("StartLocal failed: %v", err)
	}
	if !sv.Active || sv.View == nil || sv.ActiveActorID != "p1" {
		t.Fatalf("unexpected SessionView: %+v", sv)
	}

	prev, err := svc.PreviewTouch(PreviewRequest{
		Source: game.CounterRef{PlayerID: "p1", Index: 0},
		Target: game.CounterRef{PlayerID: "p2", Index: 0},
	})
	if err != nil || prev.After != 2 {
		t.Fatalf("unexpected PreviewTouch: %+v err=%v", prev, err)
	}

	res, err := svc.SubmitCommand(game.Command{
		CommandID:       "desk-cmd-1",
		MatchID:         sv.View.MatchID,
		ExpectedVersion: 0,
		Kind:            game.CmdTouch,
		Touch: &game.TouchPayload{
			Source: game.CounterRef{PlayerID: "p1", Index: 0},
			Target: game.CounterRef{PlayerID: "p2", Index: 0},
		},
	})
	if err != nil || !res.Accepted || res.Version != 1 {
		t.Fatalf("SubmitCommand failed: %+v err=%v", res, err)
	}
	if len(updates) != 1 || updates[0].Version != 1 {
		t.Fatalf("expected 1 game:update event at version 1, got %d", len(updates))
	}

	if err := svc.LeaveSession(); err != nil {
		t.Fatalf("LeaveSession failed: %v", err)
	}
	after, err := svc.GetSession()
	if err != nil || after.Active {
		t.Fatalf("expected inactive session after LeaveSession, got %+v err=%v", after, err)
	}
}
