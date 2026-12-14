package game

import (
	"fmt"
	"testing"
)

func mustTestEngine(t *testing.T, state GameState) *Engine {
	t.Helper()
	eng, err := RestoreMatch(state, nil)
	if err != nil {
		t.Fatalf("RestoreMatch failed: %v", err)
	}
	return eng
}

func makeBaseState(players ...Player) GameState {
	cfg := DefaultRuleConfig()
	return GameState{
		MatchID:     "match-test",
		RuleVersion: RuleVersion,
		RuleConfig:  cfg,
		Status:      MatchRunning,
		Players:     players,
		TurnIndex:   0,
		TurnNumber:  1,
		RoundNumber: 1,
		Phase:       PhaseAction,
		TouchBudget: cfg.DefaultTouchBudget,
		TouchUsed:   0,
		Version:     0,
		LastEventSeq: 0,
		NextID:      100,
		RNG:         newRNGState(42),
	}
}

func makePlayer(id PlayerID, hp int, c0, c1 int) Player {
	return Player{
		ID:          id,
		Name:        string(id),
		CharacterID: "default",
		HP:          hp,
		MaxHP:       4,
		Life:        LifeAlive,
		Counters: [2]Counter{
			{Value: c0},
			{Value: c1},
		},
		ActionOrdinal: 1,
	}
}

func touchCmd(ver uint64, src CounterRef, dst CounterRef) Command {
	return Command{
		CommandID:       fmt.Sprintf("cmd-touch-%d", ver),
		MatchID:         "match-test",
		ExpectedVersion: ver,
		Kind:            CmdTouch,
		Touch: &TouchPayload{
			Source: src,
			Target: dst,
		},
	}
}

func endActionCmd(ver uint64) Command {
	return Command{
		CommandID:       fmt.Sprintf("cmd-end-%d", ver),
		MatchID:         "match-test",
		ExpectedVersion: ver,
		Kind:            CmdEndAction,
	}
}

func useWineCmd(ver uint64, wineID ResourceID) Command {
	return Command{
		CommandID:       fmt.Sprintf("cmd-wine-%d", ver),
		MatchID:         "match-test",
		ExpectedVersion: ver,
		Kind:            CmdUseWine,
		UseWine:         &UseWinePayload{WineID: wineID},
	}
}

func hasEvent(events []Event, et EventType) bool {
	for _, ev := range events {
		if ev.Type == et {
			return true
		}
	}
	return false
}

func triggeredEffectIDs(events []Event) []string {
	var ids []string
	for _, ev := range events {
		if ev.Type == EventEffectTriggered {
			p := ev.Payload.(EffectTriggeredPayload)
			ids = append(ids, p.EffectID)
		}
	}
	return ids
}

// T01: 8 touches 7 -> source becomes 5, target stays 7; no combo -> grants normal shield.
func TestT01_TouchMod10AndNormalShield(t *testing.T) {
	p1 := makePlayer("p1", 4, 8, 2)
	p2 := makePlayer("p2", 4, 7, 1)
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	upd, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	snap := eng.Snapshot()
	if snap.Players[0].Counters[0].Value != 5 {
		t.Fatalf("expected p1 counter 0 = 5, got %d", snap.Players[0].Counters[0].Value)
	}
	if snap.Players[1].Counters[0].Value != 7 {
		t.Fatalf("expected p2 counter 0 unchanged (7), got %d", snap.Players[1].Counters[0].Value)
	}
	if snap.Players[0].Counters[0].Shield == nil {
		t.Fatalf("expected p1 counter 0 to receive normal shield")
	}
	if !hasEvent(upd.Events, EventTouchPerformed) || !hasEvent(upd.Events, EventCounterChanged) || !hasEvent(upd.Events, EventShieldGranted) {
		t.Fatalf("missing expected events: %+v", upd.Events)
	}
	ids := triggeredEffectIDs(upd.Events)
	if len(ids) != 1 || ids[0] != "single_5" {
		t.Fatalf("expected [single_5], got %v", ids)
	}
}

// T02: Initial 1,1 must NOT auto-trigger boomerang.
func TestT02_InitialOneOneDoesNotAutoTrigger(t *testing.T) {
	eng, err := NewMatch(MatchConfig{
		MatchID: "match-init",
		Players: []PlayerConfig{
			{ID: "p1", Name: "Alice"},
			{ID: "p2", Name: "Bob"},
		},
	}, 12345)
	if err != nil {
		t.Fatalf("NewMatch failed: %v", err)
	}

	initEvents := eng.InitEvents()
	if hasEvent(initEvents, EventEffectTriggered) {
		t.Fatalf("initial (1,1) must not trigger any effect, got events: %+v", initEvents)
	}
	snap := eng.Snapshot()
	for _, p := range snap.Players {
		if p.HP != 4 || p.MaxHP != 4 {
			t.Fatalf("player %s HP=%d/%d, want 4/4", p.ID, p.HP, p.MaxHP)
		}
		if p.Counters[0].Value != 1 || p.Counters[1].Value != 1 {
			t.Fatalf("player %s counters=%v, want [1,1]", p.ID, p.Counters)
		}
	}
	if snap.Phase != PhaseAction || snap.RoundNumber != 1 || snap.TurnNumber != 1 {
		t.Fatalf("unexpected initial phase/round/turn: %s/%d/%d", snap.Phase, snap.RoundNumber, snap.TurnNumber)
	}
}

// T03: 4,4 touching 0 -> re-triggers combo_4_4, consumes touch, NO CounterChanged.
func TestT03_TouchZeroNoCounterChangedStillTriggers(t *testing.T) {
	p1 := makePlayer("p1", 4, 4, 4)
	p2 := makePlayer("p2", 4, 0, 1)
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	upd, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !hasEvent(upd.Events, EventTouchPerformed) {
		t.Fatalf("expected TouchPerformed")
	}
	if hasEvent(upd.Events, EventCounterChanged) {
		t.Fatalf("must NOT emit CounterChanged when value unchanged")
	}
	ids := triggeredEffectIDs(upd.Events)
	if len(ids) != 1 || ids[0] != "combo_4_4" {
		t.Fatalf("expected [combo_4_4], got %v", ids)
	}
	if eng.Snapshot().TouchUsed != 1 {
		t.Fatalf("expected TouchUsed=1, got %d", eng.Snapshot().TouchUsed)
	}
}

// T04: 6,2 where 6 touches 0 -> adds another wine (A02), old wine preserved.
func TestT04_SixTouchZeroStacksWine(t *testing.T) {
	p1 := makePlayer("p1", 4, 6, 2)
	p1.Counters[0].Wines = []Wine{{ID: "wn_old", AvailableFromAction: 1}}
	p2 := makePlayer("p2", 4, 0, 1)
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	upd, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if hasEvent(upd.Events, EventCounterChanged) || hasEvent(upd.Events, EventWineExpired) {
		t.Fatalf("value did not change; must not emit CounterChanged or WineExpired")
	}
	wines := eng.Snapshot().Players[0].Counters[0].Wines
	if len(wines) != 2 {
		t.Fatalf("expected 2 wines, got %d", len(wines))
	}
	if wines[0].ID != "wn_old" || wines[1].ID == "wn_old" || wines[1].ID == "" {
		t.Fatalf("unexpected wine IDs: %+v", wines)
	}
	if wines[1].AvailableFromAction != p1.ActionOrdinal {
		t.Fatalf("expected new wine AvailableFromAction=%d, got %d", p1.ActionOrdinal, wines[1].AvailableFromAction)
	}
}

// T05: 0,0 touching 0 -> triggers combo_0_0 (乱拳), state not reset.
func TestT05_DoubleZeroTouchZero(t *testing.T) {
	p1 := makePlayer("p1", 3, 0, 0)
	p1.ExtraShields = 2
	p2 := makePlayer("p2", 4, 0, 3)
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	upd, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 1}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	ids := triggeredEffectIDs(upd.Events)
	if len(ids) != 1 || ids[0] != "combo_0_0" {
		t.Fatalf("expected [combo_0_0], got %v", ids)
	}
	snap := eng.Snapshot()
	if snap.Players[0].HP != 3 || snap.Players[0].ExtraShields != 2 {
		t.Fatalf("player state unexpectedly altered: %+v", snap.Players[0])
	}
	if snap.Players[0].Counters[0].Value != 0 || snap.Players[0].Counters[1].Value != 0 {
		t.Fatalf("counters should remain [0,0], got %+v", snap.Players[0].Counters)
	}
}

// T06: Double 0 touching non-zero -> changes source normally and resolves combo/single.
func TestT06_DoubleZeroTouchNonZero(t *testing.T) {
	cases := []struct {
		name      string
		targetVal int
		wantAfter int
		wantIDs   []string
	}{
		{"0+8=8 -> combo_0_8", 8, 8, []string{"combo_0_8"}},
		{"0+5=5 -> single_5", 5, 5, []string{"single_5"}},
		{"0+2=2 -> no effect", 2, 2, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p1 := makePlayer("p1", 4, 0, 0)
			p2 := makePlayer("p2", 4, tc.targetVal, 1)
			eng := mustTestEngine(t, makeBaseState(p1, p2))

			upd, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if eng.Snapshot().Players[0].Counters[0].Value != tc.wantAfter {
				t.Fatalf("got %d, want %d", eng.Snapshot().Players[0].Counters[0].Value, tc.wantAfter)
			}
			got := triggeredEffectIDs(upd.Events)
			if len(got) != len(tc.wantIDs) {
				t.Fatalf("got effects %v, want %v", got, tc.wantIDs)
			}
			for i := range got {
				if got[i] != tc.wantIDs[i] {
					t.Fatalf("got effects %v, want %v", got, tc.wantIDs)
				}
			}
		})
	}
}

// T07: Forming 4,4 triggers ONLY combo_4_4, NOT single_4.
func TestT07_ComboSuppressesSingle(t *testing.T) {
	p1 := makePlayer("p1", 4, 2, 4)
	p2 := makePlayer("p2", 4, 2, 1)
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	upd, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	ids := triggeredEffectIDs(upd.Events)
	if len(ids) != 1 || ids[0] != "combo_4_4" {
		t.Fatalf("expected only [combo_4_4], got %v", ids)
	}
}

// T08/T09/T10 (M1 trigger & shield grant rules for Sniper 5,8).
func TestT08_T10_SniperShieldRules(t *testing.T) {
	// T08: [3,8] 3 touches 2 -> [5,8]: grants normal shield BEFORE Sniper (A16).
	t.Run("T08_3_8_becomes_5_8", func(t *testing.T) {
		p1 := makePlayer("p1", 4, 3, 8)
		p2 := makePlayer("p2", 4, 2, 1)
		eng := mustTestEngine(t, makeBaseState(p1, p2))
		upd, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		ids := triggeredEffectIDs(upd.Events)
		if len(ids) != 2 || ids[0] != "single_5" || ids[1] != "combo_5_8" {
			t.Fatalf("expected [single_5, combo_5_8], got %v", ids)
		}
		if eng.Snapshot().Players[0].Counters[0].Shield == nil {
			t.Fatalf("expected normal shield granted on counter 0")
		}
	})

	// T09: [5,3] 3 touches 5 -> [5,8]: ONLY Sniper, existing shield preserved.
	t.Run("T09_5_3_becomes_5_8", func(t *testing.T) {
		p1 := makePlayer("p1", 4, 5, 3)
		p1.Counters[0].Shield = &Shield{ID: "sh_existing"}
		p2 := makePlayer("p2", 4, 5, 1)
		eng := mustTestEngine(t, makeBaseState(p1, p2))
		upd, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 1}, CounterRef{"p2", 0}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		ids := triggeredEffectIDs(upd.Events)
		if len(ids) != 1 || ids[0] != "combo_5_8" {
			t.Fatalf("expected [combo_5_8], got %v", ids)
		}
		sh := eng.Snapshot().Players[0].Counters[0].Shield
		if sh == nil || sh.ID != "sh_existing" {
			t.Fatalf("expected existing shield preserved, got %+v", sh)
		}
	})

	// T10: [5,8] 5 touches 0 -> both; 8 touches 0 -> only Sniper.
	t.Run("T10_5_8_touch_0", func(t *testing.T) {
		p1 := makePlayer("p1", 4, 5, 8)
		p2 := makePlayer("p2", 4, 0, 1)
		engA := mustTestEngine(t, makeBaseState(p1, p2))
		updA, err := engA.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		idsA := triggeredEffectIDs(updA.Events)
		if len(idsA) != 2 || idsA[0] != "single_5" || idsA[1] != "combo_5_8" {
			t.Fatalf("expected [single_5, combo_5_8], got %v", idsA)
		}
		if engA.Snapshot().Players[0].Counters[0].Shield == nil {
			t.Fatalf("expected shield granted when 5 touches 0 in (5,8)")
		}

		engB := mustTestEngine(t, makeBaseState(p1, p2))
		updB, err := engB.Apply("p1", touchCmd(0, CounterRef{"p1", 1}, CounterRef{"p2", 0}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		idsB := triggeredEffectIDs(updB.Events)
		if len(idsB) != 1 || idsB[0] != "combo_5_8" {
			t.Fatalf("expected [combo_5_8], got %v", idsB)
		}
		if engB.Snapshot().Players[0].Counters[0].Shield != nil {
			t.Fatalf("must not grant shield when 8 touches 0")
		}
	})
}

// T11: Leaving 5 clears its unused normal shield; other counter resources unaffected.
func TestT11_LeaveFiveClearsOnlyThatShield(t *testing.T) {
	p1 := makePlayer("p1", 4, 5, 6)
	p1.Counters[0].Shield = &Shield{ID: "sh_0"}
	p1.Counters[1].Wines = []Wine{{ID: "wn_1", AvailableFromAction: 1}}
	p2 := makePlayer("p2", 4, 2, 1)
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	upd, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	snap := eng.Snapshot()
	if snap.Players[0].Counters[0].Value != 7 {
		t.Fatalf("expected 7, got %d", snap.Players[0].Counters[0].Value)
	}
	if snap.Players[0].Counters[0].Shield != nil {
		t.Fatalf("expected shield expired on leaving 5")
	}
	if len(snap.Players[0].Counters[1].Wines) != 1 || snap.Players[0].Counters[1].Wines[0].ID != "wn_1" {
		t.Fatalf("other counter wine must be unaffected")
	}
	if !hasEvent(upd.Events, EventShieldExpired) {
		t.Fatalf("expected ShieldExpired event")
	}
}

// T12 & T13: Normal shield idempotency (A03) and Fortress 5,5 (A04).
func TestT12_T13_ShieldIdempotencyAndFortress(t *testing.T) {
	// T12a: existing shield on 5 touching 0 does not change ID or stack.
	p1 := makePlayer("p1", 4, 5, 2)
	p1.Counters[0].Shield = &Shield{ID: "sh_keep"}
	p2 := makePlayer("p2", 4, 0, 1)
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	upd, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if eng.Snapshot().Players[0].Counters[0].Shield.ID != "sh_keep" {
		t.Fatalf("shield ID should not change when already present")
	}
	if hasEvent(upd.Events, EventShieldGranted) {
		t.Fatalf("should not emit ShieldGranted when shield already exists")
	}

	// T12b: consumed shield on 5 touching 0 re-grants shield.
	p1NoSh := makePlayer("p1", 4, 5, 2)
	eng2 := mustTestEngine(t, makeBaseState(p1NoSh, p2))
	upd2, err := eng2.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if eng2.Snapshot().Players[0].Counters[0].Shield == nil || !hasEvent(upd2.Events, EventShieldGranted) {
		t.Fatalf("expected shield re-granted when previously consumed")
	}

	// T13: 5,5 Fortress repairs both 5s to 1 normal shield and adds +1 extra shield.
	p1Fort := makePlayer("p1", 4, 5, 5)
	p1Fort.Counters[0].Shield = &Shield{ID: "sh_left"}
	eng3 := mustTestEngine(t, makeBaseState(p1Fort, p2))
	upd3, err := eng3.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	snap3 := eng3.Snapshot()
	if snap3.Players[0].Counters[0].Shield == nil || snap3.Players[0].Counters[0].Shield.ID != "sh_left" {
		t.Fatalf("left shield should remain intact")
	}
	if snap3.Players[0].Counters[1].Shield == nil {
		t.Fatalf("right shield should be repaired by Fortress")
	}
	if snap3.Players[0].ExtraShields != 1 || !hasEvent(upd3.Events, EventExtraShieldChanged) {
		t.Fatalf("expected ExtraShields=1, got %d", snap3.Players[0].ExtraShields)
	}
}

// T17 & T18: Full HP wine storage, same-turn active use rejected, next-own-action active use allowed.
func TestT17_T18_WineStorageAndTiming(t *testing.T) {
	p1 := makePlayer("p1", 4, 4, 2)
	p2 := makePlayer("p2", 4, 2, 1)
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	// p1 touches 4 + 2 = 6 at full HP -> stores wine (T17).
	_, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("touch failed: %v", err)
	}
	snap := eng.Snapshot()
	if len(snap.Players[0].Counters[0].Wines) != 1 || snap.Players[0].HP != 4 {
		t.Fatalf("expected 1 stored wine at full HP, got %+v", snap.Players[0])
	}
	wineID := snap.Players[0].Counters[0].Wines[0].ID

	// T18a: Full HP active wine use is rejected.
	if _, err := eng.Apply("p1", useWineCmd(eng.Snapshot().Version, wineID)); ErrorCodeOf(err) != ErrWineNotAvailable {
		t.Fatalf("expected WINE_NOT_AVAILABLE at full HP, got %v", err)
	}

	// T18b (User-confirmed rule): Injured player CAN actively drink newly obtained wine in the SAME action phase!
	injuredState := eng.Snapshot()
	injuredState.Players[0].HP = 3
	engInjured := mustTestEngine(t, injuredState)
	v := engInjured.Snapshot().Version
	upd, err := engInjured.Apply("p1", useWineCmd(v, wineID))
	if err != nil {
		t.Fatalf("expected immediate same-turn wine use to succeed when injured, got %v", err)
	}
	after := engInjured.Snapshot()
	if after.Players[0].HP != 4 {
		t.Fatalf("expected HP healed to 4, got %d", after.Players[0].HP)
	}
	if len(after.Players[0].Counters[0].Wines) != 0 {
		t.Fatalf("expected wine consumed")
	}
	if after.TouchUsed != 1 {
		t.Fatalf("active wine use must not consume extra touch budget, got TouchUsed=%d", after.TouchUsed)
	}
	if !hasEvent(upd.Events, EventWineUsed) || !hasEvent(upd.Events, EventHPChanged) {
		t.Fatalf("expected WineUsed and HPChanged events")
	}

	// Verify optional config WineActiveFromNextOwnAction=true still enforces next-turn restriction if enabled.
	strictState := makeBaseState(makePlayer("p1", 3, 4, 2), makePlayer("p2", 4, 2, 1))
	strictState.RuleConfig.WineActiveFromNextOwnAction = true
	engStrict := mustTestEngine(t, strictState)
	if _, err := engStrict.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0})); err != nil {
		t.Fatalf("strict touch failed: %v", err)
	}
	strictWineID := engStrict.Snapshot().Players[0].Counters[0].Wines[0].ID
	if _, err := engStrict.Apply("p1", useWineCmd(1, strictWineID)); ErrorCodeOf(err) != ErrWineNotAvailable {
		t.Fatalf("expected WINE_NOT_AVAILABLE when WineActiveFromNextOwnAction=true, got %v", err)
	}
}

// T19: Leaving 6 clears all bound wines on that counter; other resources unchanged.
func TestT19_LeaveSixClearsAllBoundWines(t *testing.T) {
	p1 := makePlayer("p1", 4, 6, 5)
	p1.Counters[0].Wines = []Wine{
		{ID: "wn_a", AvailableFromAction: 1},
		{ID: "wn_b", AvailableFromAction: 2},
	}
	p1.Counters[1].Shield = &Shield{ID: "sh_keep"}
	p2 := makePlayer("p2", 4, 1, 1)
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	upd, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	snap := eng.Snapshot()
	if snap.Players[0].Counters[0].Value != 7 || len(snap.Players[0].Counters[0].Wines) != 0 {
		t.Fatalf("expected 6->7 with all wines cleared, got %+v", snap.Players[0].Counters[0])
	}
	if snap.Players[0].Counters[1].Shield == nil || snap.Players[0].Counters[1].Shield.ID != "sh_keep" {
		t.Fatalf("other counter shield must remain intact")
	}
	expiredCount := 0
	for _, ev := range upd.Events {
		if ev.Type == EventWineExpired {
			expiredCount++
		}
	}
	if expiredCount != 2 {
		t.Fatalf("expected 2 WineExpired events, got %d", expiredCount)
	}
}

// T36: Illegal commands (end before touch, second touch, wrong actor, stale version) rejected with zero mutation.
func TestT36_IllegalCommandsRejectedAtomically(t *testing.T) {
	p1 := makePlayer("p1", 4, 1, 1)
	p2 := makePlayer("p2", 4, 1, 1)
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	assertUnchanged := func(label string, fn func() error, wantCode ErrorCode) {
		t.Helper()
		beforeHash, err := eng.Snapshot().CanonicalHash()
		if err != nil {
			t.Fatalf("hash error: %v", err)
		}
		err = fn()
		if ErrorCodeOf(err) != wantCode {
			t.Fatalf("%s: got err %v (code %s), want code %s", label, err, ErrorCodeOf(err), wantCode)
		}
		afterHash, err := eng.Snapshot().CanonicalHash()
		if err != nil {
			t.Fatalf("hash error: %v", err)
		}
		if beforeHash != afterHash {
			t.Fatalf("%s: state mutated on failed Apply!", label)
		}
	}

	// End action before touch.
	assertUnchanged("end before touch", func() error {
		_, err := eng.Apply("p1", endActionCmd(0))
		return err
	}, ErrTouchRequired)

	// Non-current player touch.
	assertUnchanged("wrong actor", func() error {
		_, err := eng.Apply("p2", touchCmd(0, CounterRef{"p2", 0}, CounterRef{"p1", 0}))
		return err
	}, ErrNotYourTurn)

	// Stale version.
	assertUnchanged("stale version", func() error {
		_, err := eng.Apply("p1", touchCmd(99, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
		return err
	}, ErrStaleVersion)

	// Self-touch rejected.
	assertUnchanged("self touch", func() error {
		_, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p1", 1}))
		return err
	}, ErrInvalidCounter)

	// Valid touch succeeds.
	if _, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0})); err != nil {
		t.Fatalf("valid touch failed: %v", err)
	}

	// Second touch rejected.
	assertUnchanged("second touch", func() error {
		_, err := eng.Apply("p1", touchCmd(1, CounterRef{"p1", 1}, CounterRef{"p2", 0}))
		return err
	}, ErrTouchLimitReached)
}

// T37: Dead seat skipped across round wrap; round increments accurately.
func TestT37_DeadSeatSkippedAcrossRoundBoundary(t *testing.T) {
	p1 := makePlayer("p1", 4, 1, 3)
	p2 := makePlayer("p2", 0, 1, 1)
	p2.Life = LifeDead
	p3 := makePlayer("p3", 4, 1, 2)
	eng := mustTestEngine(t, makeBaseState(p1, p2, p3))

	// p1 touches p3 and ends -> must skip dead p2 and go to p3 (still Round 1).
	if _, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p3", 0})); err != nil {
		t.Fatalf("p1 touch failed: %v", err)
	}
	if _, err := eng.Apply("p1", endActionCmd(1)); err != nil {
		t.Fatalf("p1 end failed: %v", err)
	}
	snap := eng.Snapshot()
	if snap.Players[snap.TurnIndex].ID != "p3" || snap.RoundNumber != 1 {
		t.Fatalf("expected p3 in Round 1, got %s in Round %d", snap.Players[snap.TurnIndex].ID, snap.RoundNumber)
	}

	// p3 touches p1 and ends -> wraps to p1, RoundNumber becomes 2.
	if _, err := eng.Apply("p3", touchCmd(2, CounterRef{"p3", 0}, CounterRef{"p1", 0})); err != nil {
		t.Fatalf("p3 touch failed: %v", err)
	}
	upd, err := eng.Apply("p3", endActionCmd(3))
	if err != nil {
		t.Fatalf("p3 end failed: %v", err)
	}
	snap = eng.Snapshot()
	if snap.Players[snap.TurnIndex].ID != "p1" || snap.RoundNumber != 2 || snap.TurnNumber != 3 {
		t.Fatalf("expected p1 in Round 2 Turn 3, got %s in Round %d Turn %d", snap.Players[snap.TurnIndex].ID, snap.RoundNumber, snap.TurnNumber)
	}
	if !hasEvent(upd.Events, EventRoundStarted) {
		t.Fatalf("expected RoundStarted event on wrap")
	}
}

// T41: Exhaustive verification of all 100 (a, b) digit combinations, symmetry, Sniper exception, and single-digit fallback.
func TestT41_All100CombinationsAndMod10Table(t *testing.T) {
	cfg := DefaultRuleConfig()
	reg := DefaultRegistry(cfg)

	expectedCombos := map[ComboKey]string{
		NewComboKey(0, 0): "combo_0_0",
		NewComboKey(0, 8): "combo_0_8",
		NewComboKey(1, 1): "combo_1_1",
		NewComboKey(1, 8): "combo_1_8",
		NewComboKey(2, 2): "combo_2_2",
		NewComboKey(3, 3): "combo_3_3",
		NewComboKey(4, 4): "combo_4_4",
		NewComboKey(4, 8): "combo_4_8",
		NewComboKey(5, 5): "combo_5_5",
		NewComboKey(5, 8): "combo_5_8",
		NewComboKey(6, 6): "combo_6_6",
		NewComboKey(6, 8): "combo_6_8",
		NewComboKey(7, 7): "combo_7_7",
		NewComboKey(8, 8): "combo_8_8",
	}
	expectedSingles := map[int]string{
		0: "single_0",
		4: "single_4",
		5: "single_5",
		6: "single_6",
		7: "single_7",
		8: "single_8",
		9: "single_9",
	}

	for a := 0; a <= 9; a++ {
		for b := 0; b <= 9; b++ {
			key := NewComboKey(a, b)
			wantCombo, hasCombo := expectedCombos[key]

			// Check symmetry of LookupCombo.
			c1, ok1 := reg.LookupCombo(a, b)
			c2, ok2 := reg.LookupCombo(b, a)
			if ok1 != hasCombo || ok2 != hasCombo || c1.ID != wantCombo || c2.ID != wantCombo {
				t.Fatalf("combo (%d,%d): got (%q,%v)/(%q,%v), want (%q,%v)", a, b, c1.ID, ok1, c2.ID, ok2, wantCombo, hasCombo)
			}

			// Check ResolveTriggeredEffects with sourceNewVal = a.
			got := reg.ResolveTriggeredEffects([2]int{a, b}, a, cfg)
			if hasCombo {
				if wantCombo == "combo_5_8" && a == 5 {
					if len(got) != 2 || got[0].ID != "single_5" || got[1].ID != "combo_5_8" {
						t.Fatalf("(%d,%d) src=5: got %+v, want [single_5, combo_5_8]", a, b, got)
					}
				} else {
					if len(got) != 1 || got[0].ID != wantCombo {
						t.Fatalf("(%d,%d) src=%d: got %+v, want [%s]", a, b, a, got, wantCombo)
					}
				}
			} else {
				wantSingle, hasSingle := expectedSingles[a]
				if hasSingle {
					if len(got) != 1 || got[0].ID != wantSingle {
						t.Fatalf("(%d,%d) src=%d: got %+v, want [%s]", a, b, a, got, wantSingle)
					}
				} else if len(got) != 0 {
					t.Fatalf("(%d,%d) src=%d: expected no effect, got %+v", a, b, a, got)
				}
			}
		}
	}

	// Exhaustive 100 (source + target) % 10 check via PreviewTouch (read-only).
	for srcVal := 0; srcVal <= 9; srcVal++ {
		for dstVal := 0; dstVal <= 9; dstVal++ {
			p1 := makePlayer("p1", 4, srcVal, 1)
			p2 := makePlayer("p2", 4, dstVal, 1)
			eng := mustTestEngine(t, makeBaseState(p1, p2))
			beforeHash, _ := eng.Snapshot().CanonicalHash()

			prev, err := eng.PreviewTouch("p1", CounterRef{"p1", 0}, CounterRef{"p2", 0})
			if err != nil {
				t.Fatalf("PreviewTouch(%d+%d) error: %v", srcVal, dstVal, err)
			}
			wantAfter := (srcVal + dstVal) % 10
			if prev.After != wantAfter || prev.Changed != (wantAfter != srcVal) {
				t.Fatalf("PreviewTouch(%d+%d): got after=%d changed=%v, want %d", srcVal, dstVal, prev.After, prev.Changed, wantAfter)
			}
			afterHash, _ := eng.Snapshot().CanonicalHash()
			if beforeHash != afterHash {
				t.Fatalf("PreviewTouch mutated state!")
			}
		}
	}
}

// Determinism: identical seed and command sequence produce identical canonical hashes and events.
func TestDeterminism_SameSeedSameHash(t *testing.T) {
	cfg := MatchConfig{
		MatchID: "match-det",
		Players: []PlayerConfig{
			{ID: "p1", Name: "P1"},
			{ID: "p2", Name: "P2"},
			{ID: "p3", Name: "P3"},
		},
	}
	e1, err := NewMatch(cfg, 987654321)
	if err != nil {
		t.Fatalf("NewMatch 1 failed: %v", err)
	}
	e2, err := NewMatch(cfg, 987654321)
	if err != nil {
		t.Fatalf("NewMatch 2 failed: %v", err)
	}

	h1, _ := e1.Snapshot().CanonicalHash()
	h2, _ := e2.Snapshot().CanonicalHash()
	if h1 != h2 {
		t.Fatalf("initial hashes differ: %s vs %s", h1, h2)
	}

	firstActor := e1.Snapshot().Players[e1.Snapshot().TurnIndex].ID
	otherActor := e1.Snapshot().Players[(e1.Snapshot().TurnIndex+1)%3].ID
	cmd := Command{
		CommandID:       "c1",
		MatchID:         "match-det",
		ExpectedVersion: 0,
		Kind:            CmdTouch,
		Touch: &TouchPayload{
			Source: CounterRef{PlayerID: firstActor, Index: 0},
			Target: CounterRef{PlayerID: otherActor, Index: 0},
		},
	}
	if _, err := e1.Apply(firstActor, cmd); err != nil {
		t.Fatalf("e1 apply failed: %v", err)
	}
	if _, err := e2.Apply(firstActor, cmd); err != nil {
		t.Fatalf("e2 apply failed: %v", err)
	}

	h1, _ = e1.Snapshot().CanonicalHash()
	h2, _ = e2.Snapshot().CanonicalHash()
	if h1 != h2 {
		t.Fatalf("post-apply hashes differ: %s vs %s", h1, h2)
	}
}

func TestViewAndLegalActions(t *testing.T) {
	p1 := makePlayer("p1", 3, 6, 5)
	p1.Counters[0].Wines = []Wine{{ID: "wn_ready", AvailableFromAction: 1}}
	p1.Counters[1].Shield = &Shield{ID: "sh_1"}
	p2 := makePlayer("p2", 4, 2, 3)
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	v1 := eng.ViewFor("p1")
	if v1.CurrentPlayerID != "p1" || !v1.LegalActions.CanTouch || v1.LegalActions.CanEndAction {
		t.Fatalf("unexpected p1 legal actions: %+v", v1.LegalActions)
	}
	if len(v1.LegalActions.TouchOptions) != 4 {
		t.Fatalf("expected 4 touch options in 2-player match, got %d", len(v1.LegalActions.TouchOptions))
	}
	if len(v1.LegalActions.UsableWines) != 1 || v1.LegalActions.UsableWines[0] != "wn_ready" {
		t.Fatalf("expected wn_ready usable, got %+v", v1.LegalActions.UsableWines)
	}
	if !v1.Players[0].Counters[0].Wines[0].UsableNow {
		t.Fatalf("expected UsableNow=true for wn_ready")
	}

	v2 := eng.ViewFor("p2")
	if v2.LegalActions.CanTouch || v2.LegalActions.CanEndAction || len(v2.LegalActions.UsableWines) != 0 {
		t.Fatalf("non-turn player p2 should have no legal actions: %+v", v2.LegalActions)
	}
}

func TestInvariantsAndNewMatchValidation(t *testing.T) {
	// NewMatch validation errors.
	if _, err := NewMatch(MatchConfig{MatchID: "", Players: []PlayerConfig{{ID: "p1"}, {ID: "p2"}}}, 1); ErrorCodeOf(err) != ErrInvalidCommand {
		t.Fatalf("expected INVALID_COMMAND for empty matchId, got %v", err)
	}
	if _, err := NewMatch(MatchConfig{MatchID: "m1", Players: []PlayerConfig{{ID: "p1"}}}, 1); ErrorCodeOf(err) != ErrInvalidCommand {
		t.Fatalf("expected INVALID_COMMAND for 1 player, got %v", err)
	}

	// Shield on non-5 violates invariant.
	bad := makeBaseState(makePlayer("p1", 4, 4, 1), makePlayer("p2", 4, 1, 1))
	bad.Players[0].Counters[0].Shield = &Shield{ID: "sh_bad"}
	if _, err := RestoreMatch(bad, nil); ErrorCodeOf(err) != ErrInvariantViolation {
		t.Fatalf("expected INVARIANT_VIOLATION for shield on 4, got %v", err)
	}

	// Wine on non-6 violates invariant.
	bad2 := makeBaseState(makePlayer("p1", 4, 5, 1), makePlayer("p2", 4, 1, 1))
	bad2.Players[0].Counters[0].Wines = []Wine{{ID: "wn_bad", AvailableFromAction: 1}}
	if _, err := RestoreMatch(bad2, nil); ErrorCodeOf(err) != ErrInvariantViolation {
		t.Fatalf("expected INVARIANT_VIOLATION for wine on 5, got %v", err)
	}

	// Duplicate resource ID violates invariant.
	bad3 := makeBaseState(makePlayer("p1", 4, 5, 5), makePlayer("p2", 4, 1, 1))
	bad3.Players[0].Counters[0].Shield = &Shield{ID: "dup_id"}
	bad3.Players[0].Counters[1].Shield = &Shield{ID: "dup_id"}
	if _, err := RestoreMatch(bad3, nil); ErrorCodeOf(err) != ErrInvariantViolation {
		t.Fatalf("expected INVARIANT_VIOLATION for duplicate resource ID, got %v", err)
	}

	// Dead player with extra shields violates invariant.
	bad4 := makeBaseState(makePlayer("p1", 4, 1, 1), makePlayer("p2", 0, 1, 1))
	bad4.Players[1].Life = LifeDead
	bad4.Players[1].ExtraShields = 1
	if _, err := RestoreMatch(bad4, nil); ErrorCodeOf(err) != ErrInvariantViolation {
		t.Fatalf("expected INVARIANT_VIOLATION for dead player with extra shields, got %v", err)
	}
}

