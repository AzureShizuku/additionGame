package storage

import (
	"os"
	"path/filepath"
	"testing"

	"additiongame/internal/game"
)

// I09: SQLite save -> restore consistency and corrupted file error detection.
func TestI09_SQLiteSaveRestoreAndCorruption(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	eng, err := game.NewMatch(game.MatchConfig{
		MatchID:       "m-sql-1",
		KeepSeatOrder: true,
		Players: []game.PlayerConfig{
			{ID: "p1", Name: "Alice"},
			{ID: "p2", Name: "Bob"},
		},
	}, 2026)
	if err != nil {
		t.Fatalf("NewMatch failed: %v", err)
	}

	if err := st.CreateMatch("local", 2026, eng.Snapshot(), eng.InitEvents()); err != nil {
		t.Fatalf("CreateMatch failed: %v", err)
	}

	cmd := game.Command{
		CommandID:       "c-1",
		MatchID:         "m-sql-1",
		ExpectedVersion: 0,
		Kind:            game.CmdTouch,
		Touch: &game.TouchPayload{
			Source: game.CounterRef{PlayerID: "p1", Index: 0},
			Target: game.CounterRef{PlayerID: "p2", Index: 0},
		},
	}
	upd, err := eng.Apply("p1", cmd)
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	if err := st.RecordTurn("p1", cmd, upd.Events, eng.Snapshot()); err != nil {
		t.Fatalf("RecordTurn failed: %v", err)
	}

	// Re-open DB from disk and verify latest snapshot matches canonical hash.
	_ = st.Close()
	st2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("re-Open failed: %v", err)
	}
	defer st2.Close()

	restored, err := st2.LoadLatestSnapshot("m-sql-1")
	if err != nil {
		t.Fatalf("LoadLatestSnapshot failed: %v", err)
	}
	hOrig, _ := eng.Snapshot().CanonicalHash()
	hRest, _ := restored.CanonicalHash()
	if hOrig != hRest {
		t.Fatalf("restored hash mismatch: %s vs %s", hOrig, hRest)
	}

	list, err := st2.ListMatches(10)
	if err != nil || len(list) != 1 || list[0].MaxVersion != 1 {
		t.Fatalf("unexpected ListMatches: %+v err=%v", list, err)
	}

	// Tamper with snapshot hash in DB -> must fail cleanly with explicit error.
	if _, err := st2.db.Exec(`UPDATE match_snapshots SET state_hash = 'tampered' WHERE match_id = 'm-sql-1' AND version = 1`); err != nil {
		t.Fatalf("tamper exec failed: %v", err)
	}
	if _, err := st2.LoadLatestSnapshot("m-sql-1"); err == nil {
		t.Fatalf("expected error on tampered snapshot hash")
	}

	// Corrupted DB file on disk -> Open must fail clearly.
	badPath := filepath.Join(dir, "corrupt.db")
	_ = os.WriteFile(badPath, []byte("not a sqlite database file at all"), 0o600)
	if _, err := Open(badPath); err == nil {
		t.Fatalf("expected error opening corrupted sqlite file")
	}
}
