package replay

import (
	"path/filepath"
	"testing"

	"additiongame/internal/game"
	"additiongame/internal/storage"
)

func TestReplay_VerifyAndDetectTamper(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "replay.db")
	st, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	eng, err := game.NewMatch(game.MatchConfig{
		MatchID:       "m-rep-1",
		KeepSeatOrder: true,
		Players: []game.PlayerConfig{
			{ID: "p1", Name: "P1"},
			{ID: "p2", Name: "P2"},
		},
	}, 555)
	if err != nil {
		t.Fatalf("NewMatch failed: %v", err)
	}
	if err := st.CreateMatch("local", 555, eng.Snapshot(), eng.InitEvents()); err != nil {
		t.Fatalf("CreateMatch failed: %v", err)
	}

	cmd1 := game.Command{
		CommandID:       "r1",
		MatchID:         "m-rep-1",
		ExpectedVersion: 0,
		Kind:            game.CmdTouch,
		Touch: &game.TouchPayload{
			Source: game.CounterRef{PlayerID: "p1", Index: 0},
			Target: game.CounterRef{PlayerID: "p2", Index: 0},
		},
	}
	u1, _ := eng.Apply("p1", cmd1)
	_ = st.RecordTurn("p1", cmd1, u1.Events, eng.Snapshot())

	cmd2 := game.Command{
		CommandID:       "r2",
		MatchID:         "m-rep-1",
		ExpectedVersion: 1,
		Kind:            game.CmdEndAction,
	}
	u2, _ := eng.Apply("p1", cmd2)
	_ = st.RecordTurn("p1", cmd2, u2.Events, eng.Snapshot())

	arch, err := st.LoadMatchArchive("m-rep-1")
	if err != nil {
		t.Fatalf("LoadMatchArchive failed: %v", err)
	}

	tl, err := VerifyAndReplay(arch)
	if err != nil {
		t.Fatalf("VerifyAndReplay failed: %v", err)
	}
	if !tl.Verified || len(tl.Frames) != 3 {
		t.Fatalf("expected verified 3 frames (v0,v1,v2), got verified=%v frames=%d", tl.Verified, len(tl.Frames))
	}

	// Tampering with recorded command hash must fail verification.
	arch.Commands[0].StateHash = "deadbeef"
	if _, err := VerifyAndReplay(arch); err == nil {
		t.Fatalf("expected hash mismatch error on tampered replay")
	}

	// Rule version mismatch should NOT error, but refuse re-execution and return saved events only.
	arch.RuleVersion = "v0.0-old"
	tlOld, err := VerifyAndReplay(arch)
	if err != nil || tlOld.Verified || len(tlOld.SavedEvents) == 0 {
		t.Fatalf("expected read-only event fallback on rule version mismatch, got %+v err=%v", tlOld, err)
	}
}
