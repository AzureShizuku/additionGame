package game

import (
	"encoding/json"
	"fmt"
	"testing"
)

func selectTargetsCmd(ver uint64, reqID string, targets ...TargetRef) Command {
	return Command{
		CommandID:       fmt.Sprintf("cmd-sel-%d", ver),
		MatchID:         "match-test",
		ExpectedVersion: ver,
		Kind:            CmdSelectTargets,
		SelectTargets: &SelectTargetsPayload{
			RequestID: reqID,
			Targets:   targets,
		},
	}
}

func allocateDamageCmd(ver uint64, reqID string, allocs ...DamageAllocation) Command {
	return Command{
		CommandID:       fmt.Sprintf("cmd-alloc-%d", ver),
		MatchID:         "match-test",
		ExpectedVersion: ver,
		Kind:            CmdAllocateDamage,
		AllocateDamage: &AllocateDamagePayload{
			RequestID:   reqID,
			Allocations: allocs,
		},
	}
}

func selectCounterCmd(ver uint64, reqID string, c CounterRef) Command {
	return Command{
		CommandID:       fmt.Sprintf("cmd-swap-%d", ver),
		MatchID:         "match-test",
		ExpectedVersion: ver,
		Kind:            CmdSelectCounter,
		SelectCounter: &SelectCounterPayload{
			RequestID: reqID,
			Counter:   c,
		},
	}
}

func rescueWineCmd(ver uint64, reqID string, wineID ResourceID) Command {
	return Command{
		CommandID:       fmt.Sprintf("cmd-rw-%d", ver),
		MatchID:         "match-test",
		ExpectedVersion: ver,
		Kind:            CmdRescueWine,
		RescueWine: &RescueWinePayload{
			RequestID: reqID,
			WineID:    wineID,
		},
	}
}

func passRescueCmd(ver uint64, reqID string) Command {
	return Command{
		CommandID:       fmt.Sprintf("cmd-pr-%d", ver),
		MatchID:         "match-test",
		ExpectedVersion: ver,
		Kind:            CmdPassRescue,
		PassRescue: &PassRescuePayload{
			RequestID: reqID,
		},
	}
}

// T14, T15, T16: Hook (9) swap rules, shield grant on 5, resource expiry on leaving 5/6, no recursive 9/6 trigger.
func TestT14_T16_HookSwapRules(t *testing.T) {
	// T14 & T15a: p1 has [9, 2], touches p2's 0 -> triggers Hook -> swaps 9 with p2's 5 (which has sh_p2).
	// Result: p1 gets 5 + NEW normal shield; p2 gets 9, old sh_p2 expired (not transferred), NO recursive Hook!
	p1 := makePlayer("p1", 4, 9, 2)
	p2 := makePlayer("p2", 4, 0, 5)
	p2.Counters[1].Shield = &Shield{ID: "sh_p2"}
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	upd1, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("touch failed: %v", err)
	}
	if upd1.Pending == nil || upd1.Pending.Kind != PendingSwapCounter {
		t.Fatalf("expected PendingSwapCounter, got %+v", upd1.Pending)
	}

	upd2, err := eng.Apply("p1", selectCounterCmd(1, upd1.Pending.RequestID, CounterRef{"p2", 1}))
	if err != nil {
		t.Fatalf("swap failed: %v", err)
	}
	if upd2.Pending != nil {
		t.Fatalf("swap must NOT recursively trigger Hook or any combo, got pending %+v", upd2.Pending)
	}
	snap := eng.Snapshot()
	if snap.Players[0].Counters[0].Value != 5 || snap.Players[0].Counters[0].Shield == nil {
		t.Fatalf("p1 should have 5 with newly granted normal shield, got %+v", snap.Players[0].Counters[0])
	}
	if snap.Players[0].Counters[0].Shield.ID == "sh_p2" {
		t.Fatalf("old shield must expire, not transfer with digit")
	}
	if snap.Players[1].Counters[1].Value != 9 || snap.Players[1].Counters[1].Shield != nil {
		t.Fatalf("p2 should have 9 with no shield, got %+v", snap.Players[1].Counters[1])
	}
	if !hasEvent(upd2.Events, EventCountersSwapped) || !hasEvent(upd2.Events, EventShieldExpired) || !hasEvent(upd2.Events, EventShieldGranted) {
		t.Fatalf("missing expected swap events: %+v", upd2.Events)
	}

	// T15b & T16: swapping with opponent's 6 (with wine) expires opponent's wine and does NOT grant wine to p1.
	p1b := makePlayer("p1", 4, 9, 2)
	p2b := makePlayer("p2", 4, 0, 6)
	p2b.Counters[1].Wines = []Wine{{ID: "wn_p2", AvailableFromAction: 1}}
	eng2 := mustTestEngine(t, makeBaseState(p1b, p2b))

	u1, err := eng2.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("touch failed: %v", err)
	}
	u2, err := eng2.Apply("p1", selectCounterCmd(1, u1.Pending.RequestID, CounterRef{"p2", 1}))
	if err != nil {
		t.Fatalf("swap failed: %v", err)
	}
	snap2 := eng2.Snapshot()
	if snap2.Players[0].Counters[0].Value != 6 || len(snap2.Players[0].Counters[0].Wines) != 0 {
		t.Fatalf("swapping into 6 must NOT grant wine (T16), got %+v", snap2.Players[0].Counters[0])
	}
	if snap2.Players[1].Counters[1].Value != 9 || len(snap2.Players[1].Counters[1].Wines) != 0 {
		t.Fatalf("opponent leaving 6 must expire wine (T15), got %+v", snap2.Players[1].Counters[1])
	}
	if !hasEvent(u2.Events, EventWineExpired) || hasEvent(u2.Events, EventWineGranted) {
		t.Fatalf("expected WineExpired and no WineGranted, got %+v", u2.Events)
	}
}

// T20, T21, T22, T23: Boomerang (1,1) multi-target & A09 shield-first ordering & 1-target fallback.
func TestT20_T23_BoomerangMultiTargetAndOrdering(t *testing.T) {
	// T20: B body + B wine (B has 1 normal shield) -> B shield & wine both gone, HP unchanged.
	t.Run("T20_BodyAndWine", func(t *testing.T) {
		p1 := makePlayer("p1", 4, 1, 1)
		p2 := makePlayer("p2", 4, 5, 6)
		p2.Counters[0].Shield = &Shield{ID: "sh_b"}
		p2.Counters[1].Wines = []Wine{{ID: "wn_b", AvailableFromAction: 1}}
		p3 := makePlayer("p3", 4, 0, 1)
		eng := mustTestEngine(t, makeBaseState(p1, p2, p3))

		u1, _ := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p3", 0}))
		_, err := eng.Apply("p1", selectTargetsCmd(1, u1.Pending.RequestID,
			TargetRef{Kind: TargetPlayer, PlayerID: "p2"},
			TargetRef{Kind: TargetWine, PlayerID: "p2", ResourceID: "wn_b"},
		))
		if err != nil {
			t.Fatalf("select targets failed: %v", err)
		}
		b := eng.Snapshot().Players[1]
		if b.HP != 4 || b.Counters[0].Shield != nil || len(b.Counters[1].Wines) != 0 {
			t.Fatalf("T20 failed: B=%+v", b)
		}
	})

	// T21: B shield + B wine -> both destroyed, HP unchanged.
	t.Run("T21_ShieldAndWine", func(t *testing.T) {
		p1 := makePlayer("p1", 4, 1, 1)
		p2 := makePlayer("p2", 4, 5, 6)
		p2.Counters[0].Shield = &Shield{ID: "sh_b"}
		p2.Counters[1].Wines = []Wine{{ID: "wn_b", AvailableFromAction: 1}}
		p3 := makePlayer("p3", 4, 0, 1)
		eng := mustTestEngine(t, makeBaseState(p1, p2, p3))

		u1, _ := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p3", 0}))
		_, err := eng.Apply("p1", selectTargetsCmd(1, u1.Pending.RequestID,
			TargetRef{Kind: TargetShield, PlayerID: "p2", ResourceID: "sh_b"},
			TargetRef{Kind: TargetWine, PlayerID: "p2", ResourceID: "wn_b"},
		))
		if err != nil {
			t.Fatalf("select targets failed: %v", err)
		}
		b := eng.Snapshot().Players[1]
		if b.HP != 4 || b.Counters[0].Shield != nil || len(b.Counters[1].Wines) != 0 {
			t.Fatalf("T21 failed: B=%+v", b)
		}
	})

	// T22: B body + B shield (even if player passed body first!) -> shield destroyed FIRST (A09), then HP -1, wine kept.
	t.Run("T22_BodyAndShield_ShieldFirst", func(t *testing.T) {
		p1 := makePlayer("p1", 4, 1, 1)
		p2 := makePlayer("p2", 4, 5, 6)
		p2.Counters[0].Shield = &Shield{ID: "sh_b"}
		p2.Counters[1].Wines = []Wine{{ID: "wn_b", AvailableFromAction: 1}}
		p3 := makePlayer("p3", 4, 0, 1)
		eng := mustTestEngine(t, makeBaseState(p1, p2, p3))

		u1, _ := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p3", 0}))
		_, err := eng.Apply("p1", selectTargetsCmd(1, u1.Pending.RequestID,
			TargetRef{Kind: TargetPlayer, PlayerID: "p2"},
			TargetRef{Kind: TargetShield, PlayerID: "p2", ResourceID: "sh_b"},
		))
		if err != nil {
			t.Fatalf("select targets failed: %v", err)
		}
		b := eng.Snapshot().Players[1]
		if b.HP != 3 || b.Counters[0].Shield != nil || len(b.Counters[1].Wines) != 1 {
			t.Fatalf("T22 failed: expected HP=3, shield=nil, 1 wine kept; got B=%+v", b)
		}
	})

	// T23: 2-player match where B has only body -> Boomerang reduces to 1 target, 1 damage.
	t.Run("T23_SingleTargetFallback", func(t *testing.T) {
		p1 := makePlayer("p1", 4, 1, 1)
		p2 := makePlayer("p2", 4, 0, 2)
		eng := mustTestEngine(t, makeBaseState(p1, p2))

		u1, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
		if err != nil {
			t.Fatalf("touch failed: %v", err)
		}
		if u1.Pending.Options.MinTargets != 1 || u1.Pending.Options.MaxTargets != 1 {
			t.Fatalf("expected 1..1 targets, got %d..%d", u1.Pending.Options.MinTargets, u1.Pending.Options.MaxTargets)
		}
		_, err = eng.Apply("p1", selectTargetsCmd(1, u1.Pending.RequestID, TargetRef{Kind: TargetPlayer, PlayerID: "p2"}))
		if err != nil {
			t.Fatalf("select target failed: %v", err)
		}
		if eng.Snapshot().Players[1].HP != 3 {
			t.Fatalf("expected B HP=3, got %d", eng.Snapshot().Players[1].HP)
		}
	})
}

// T24, T25, T26, T27: No overflow on resource, wine unprotected by shields, shield absorb order (A10), shield-piercing.
func TestT24_T27_DamageAndShieldAbsorption(t *testing.T) {
	// T24: Dual Blades (4,4 = 2 dmg) directly attacking normal shield -> shield destroyed, no HP overflow.
	t.Run("T24_NoOverflowOnShield", func(t *testing.T) {
		p1 := makePlayer("p1", 4, 4, 4)
		p2 := makePlayer("p2", 4, 0, 5)
		p2.Counters[1].Shield = &Shield{ID: "sh_b"}
		eng := mustTestEngine(t, makeBaseState(p1, p2))

		u1, _ := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
		_, err := eng.Apply("p1", selectTargetsCmd(1, u1.Pending.RequestID, TargetRef{Kind: TargetShield, PlayerID: "p2", ResourceID: "sh_b"}))
		if err != nil {
			t.Fatalf("attack shield failed: %v", err)
		}
		b := eng.Snapshot().Players[1]
		if b.HP != 4 || b.Counters[1].Shield != nil {
			t.Fatalf("T24 failed: expected HP=4 and shield destroyed, got %+v", b)
		}
	})

	// T25: Attacking wine when B has both normal shield and extra shield -> wine destroyed, all shields & HP intact.
	t.Run("T25_WineNotProtectedByShields", func(t *testing.T) {
		p1 := makePlayer("p1", 4, 4, 2)
		p2 := makePlayer("p2", 4, 5, 6)
		p2.Counters[0].Shield = &Shield{ID: "sh_b"}
		p2.Counters[1].Wines = []Wine{{ID: "wn_b", AvailableFromAction: 1}}
		p2.ExtraShields = 2
		p3 := makePlayer("p3", 4, 0, 1)
		eng := mustTestEngine(t, makeBaseState(p1, p2, p3))

		u1, _ := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p3", 0}))
		_, err := eng.Apply("p1", selectTargetsCmd(1, u1.Pending.RequestID, TargetRef{Kind: TargetWine, PlayerID: "p2", ResourceID: "wn_b"}))
		if err != nil {
			t.Fatalf("attack wine failed: %v", err)
		}
		b := eng.Snapshot().Players[1]
		if b.HP != 4 || b.Counters[0].Shield == nil || b.ExtraShields != 2 || len(b.Counters[1].Wines) != 0 {
			t.Fatalf("T25 failed: got %+v", b)
		}
	})

	// T26: Body has 1 normal shield + 1 extra shield, takes 2 damage -> both shields consumed, HP unchanged.
	// Also verify A10: when 2 normal shields exist and 1 damage hits body, counter 0 shield is consumed before counter 1.
	t.Run("T26_ShieldAbsorbOrder", func(t *testing.T) {
		p1 := makePlayer("p1", 4, 4, 4)
		p2 := makePlayer("p2", 4, 0, 5)
		p2.Counters[1].Shield = &Shield{ID: "sh_b"}
		p2.ExtraShields = 1
		eng := mustTestEngine(t, makeBaseState(p1, p2))

		u1, _ := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
		_, err := eng.Apply("p1", selectTargetsCmd(1, u1.Pending.RequestID, TargetRef{Kind: TargetPlayer, PlayerID: "p2"}))
		if err != nil {
			t.Fatalf("attack body failed: %v", err)
		}
		b := eng.Snapshot().Players[1]
		if b.HP != 4 || b.Counters[1].Shield != nil || b.ExtraShields != 0 {
			t.Fatalf("T26 failed: got %+v", b)
		}

		// A10 left-before-right normal shield consumption.
		p1a := makePlayer("p1", 4, 4, 2)
		p2a := makePlayer("p2", 4, 5, 5)
		p2a.Counters[0].Shield = &Shield{ID: "sh_left"}
		p2a.Counters[1].Shield = &Shield{ID: "sh_right"}
		p3a := makePlayer("p3", 4, 0, 1)
		engA := mustTestEngine(t, makeBaseState(p1a, p2a, p3a))
		ua, _ := engA.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p3", 0}))
		_, err = engA.Apply("p1", selectTargetsCmd(1, ua.Pending.RequestID, TargetRef{Kind: TargetPlayer, PlayerID: "p2"}))
		if err != nil {
			t.Fatalf("A10 attack failed: %v", err)
		}
		ba := engA.Snapshot().Players[1]
		if ba.Counters[0].Shield != nil || ba.Counters[1].Shield == nil || ba.Counters[1].Shield.ID != "sh_right" {
			t.Fatalf("A10 failed: counter 0 shield must be consumed before counter 1, got %+v", ba.Counters)
		}
	})

	// T27: Silenced Pistol (6,8) and Telekinesis (2,2) bypass both normal and extra shields.
	t.Run("T27_IgnoreShield", func(t *testing.T) {
		for _, pair := range [][2]int{{6, 8}, {2, 2}} {
			p1 := makePlayer("p1", 4, pair[0], pair[1])
			p2 := makePlayer("p2", 4, 0, 5)
			p2.Counters[1].Shield = &Shield{ID: "sh_b"}
			p2.ExtraShields = 2
			eng := mustTestEngine(t, makeBaseState(p1, p2))

			u1, _ := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
			_, err := eng.Apply("p1", selectTargetsCmd(1, u1.Pending.RequestID, TargetRef{Kind: TargetPlayer, PlayerID: "p2"}))
			if err != nil {
				t.Fatalf("pair %v attack failed: %v", pair, err)
			}
			b := eng.Snapshot().Players[1]
			if b.HP != 3 || b.Counters[1].Shield == nil || b.ExtraShields != 2 {
				t.Fatalf("T27 failed for %v: expected HP=3 with all shields intact, got %+v", pair, b)
			}
		}
	})
}

// T28: Twin Eagles (8,8) split & concentrated allocation and illegal allocation rejection.
func TestT28_TwinEaglesSplitDamage(t *testing.T) {
	p1 := makePlayer("p1", 4, 8, 8)
	p2 := makePlayer("p2", 4, 0, 1)
	p3 := makePlayer("p3", 4, 1, 1)
	eng := mustTestEngine(t, makeBaseState(p1, p2, p3))

	u1, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil || u1.Pending == nil || u1.Pending.Kind != PendingSplitDamage {
		t.Fatalf("expected PendingSplitDamage, got %+v err=%v", u1.Pending, err)
	}
	reqID := u1.Pending.RequestID

	// Reject duplicate target (1+1 to same target).
	if _, err := eng.Apply("p1", allocateDamageCmd(1, reqID,
		DamageAllocation{Target: TargetRef{Kind: TargetPlayer, PlayerID: "p2"}, Amount: 1},
		DamageAllocation{Target: TargetRef{Kind: TargetPlayer, PlayerID: "p2"}, Amount: 1},
	)); ErrorCodeOf(err) != ErrDuplicateTarget {
		t.Fatalf("expected DUPLICATE_TARGET, got %v", err)
	}
	// Reject total 3.
	if _, err := eng.Apply("p1", allocateDamageCmd(1, reqID,
		DamageAllocation{Target: TargetRef{Kind: TargetPlayer, PlayerID: "p2"}, Amount: 3},
	)); ErrorCodeOf(err) != ErrInvalidAllocation {
		t.Fatalf("expected INVALID_ALLOCATION for sum 3, got %v", err)
	}
	// Reject amount 0.
	if _, err := eng.Apply("p1", allocateDamageCmd(1, reqID,
		DamageAllocation{Target: TargetRef{Kind: TargetPlayer, PlayerID: "p2"}, Amount: 2},
		DamageAllocation{Target: TargetRef{Kind: TargetPlayer, PlayerID: "p3"}, Amount: 0},
	)); ErrorCodeOf(err) != ErrInvalidAllocation {
		t.Fatalf("expected INVALID_ALLOCATION for amount 0, got %v", err)
	}

	// Valid split 1 + 1.
	engSplit := mustTestEngine(t, eng.Snapshot())
	if _, err := engSplit.Apply("p1", allocateDamageCmd(1, reqID,
		DamageAllocation{Target: TargetRef{Kind: TargetPlayer, PlayerID: "p2"}, Amount: 1},
		DamageAllocation{Target: TargetRef{Kind: TargetPlayer, PlayerID: "p3"}, Amount: 1},
	)); err != nil {
		t.Fatalf("valid split 1+1 failed: %v", err)
	}
	if engSplit.Snapshot().Players[1].HP != 3 || engSplit.Snapshot().Players[2].HP != 3 {
		t.Fatalf("expected p2=3, p3=3")
	}

	// Valid concentrated 2.
	if _, err := eng.Apply("p1", allocateDamageCmd(1, reqID,
		DamageAllocation{Target: TargetRef{Kind: TargetPlayer, PlayerID: "p2"}, Amount: 2},
	)); err != nil {
		t.Fatalf("valid concentrated 2 failed: %v", err)
	}
	if eng.Snapshot().Players[1].HP != 2 || eng.Snapshot().Players[2].HP != 4 {
		t.Fatalf("expected p2=2, p3=4")
	}
}

// T29: Bull Charge (6,6) heals self +2 (capped at MaxHP, no wine added) then attacks 1 target (including self).
func TestT29_BullChargeHealAndSelfTarget(t *testing.T) {
	p1 := makePlayer("p1", 3, 6, 6)
	p2 := makePlayer("p2", 4, 0, 1)
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	u1, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("touch failed: %v", err)
	}
	// Already healed from 3 -> 4 (capped at MaxHP=4), no wine added.
	mid := eng.Snapshot()
	if mid.Players[0].HP != 4 || len(mid.Players[0].Counters[0].Wines) != 0 || len(mid.Players[0].Counters[1].Wines) != 0 {
		t.Fatalf("expected HP=4 and no wines added, got %+v", mid.Players[0])
	}
	// Target self body (A08).
	if _, err := eng.Apply("p1", selectTargetsCmd(1, u1.Pending.RequestID, TargetRef{Kind: TargetPlayer, PlayerID: "p1"})); err != nil {
		t.Fatalf("bull self-target failed: %v", err)
	}
	if eng.Snapshot().Players[0].HP != 3 {
		t.Fatalf("expected p1 HP=3 after self-hit, got %d", eng.Snapshot().Players[0].HP)
	}
}

// T30, T31, T32, T33: Dying & rescue order, self-rescue (with new wine), consecutive rescue (A11), death & skip.
func TestT30_T33_DyingAndRescueFlows(t *testing.T) {
	// T30: Self at HP 0 with newly created wine -> self-rescue to HP 1, rescue ends immediately.
	t.Run("T30_SelfRescueWithNewWine", func(t *testing.T) {
		p1 := makePlayer("p1", 4, 4, 2)
		p2 := makePlayer("p2", 1, 6, 2)
		p2.Counters[0].Wines = []Wine{{ID: "wn_new", AvailableFromAction: 99}} // Not yet actively usable, but valid for rescue!
		p3 := makePlayer("p3", 4, 0, 1)
		eng := mustTestEngine(t, makeBaseState(p1, p2, p3))

		u1, _ := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p3", 0}))
		u2, err := eng.Apply("p1", selectTargetsCmd(1, u1.Pending.RequestID, TargetRef{Kind: TargetPlayer, PlayerID: "p2"}))
		if err != nil {
			t.Fatalf("attack failed: %v", err)
		}
		if u2.Pending == nil || u2.Pending.Kind != PendingRescue || u2.Pending.ActorID != "p2" {
			t.Fatalf("expected rescue prompt for p2 (p1 has no wine), got %+v", u2.Pending)
		}
		u3, err := eng.Apply("p2", rescueWineCmd(2, u2.Pending.RequestID, "wn_new"))
		if err != nil {
			t.Fatalf("self rescue failed: %v", err)
		}
		if u3.Pending != nil {
			t.Fatalf("rescue should end immediately upon HP > 0, got %+v", u3.Pending)
		}
		b := eng.Snapshot().Players[1]
		if b.HP != 1 || b.Life != LifeAlive || len(b.Counters[0].Wines) != 0 {
			t.Fatalf("T30 failed: B=%+v", b)
		}
	})

	// T31 & T32: HP -1, seat order A -> B -> C -> D (skipping dead/no-wine), consecutive 2-wine rescue (A11) & pass to next seat.
	t.Run("T31_T32_RescueOrderAndConsecutiveUse", func(t *testing.T) {
		pA := makePlayer("A", 4, 4, 4) // Dual Blades = 2 dmg
		pB := makePlayer("B", 4, 6, 1)
		pB.Counters[0].Wines = []Wine{
			{ID: "wn_b1", AvailableFromAction: 1},
			{ID: "wn_b2", AvailableFromAction: 1},
		}
		pC := makePlayer("C", 1, 0, 1) // Will drop to -1 HP
		pD := makePlayer("D", 4, 6, 1)
		pD.Counters[0].Wines = []Wine{{ID: "wn_d1", AvailableFromAction: 1}}

		eng := mustTestEngine(t, makeBaseState(pA, pB, pC, pD))
		u1, _ := eng.Apply("A", touchCmd(0, CounterRef{"A", 0}, CounterRef{"C", 0}))
		u2, _ := eng.Apply("A", selectTargetsCmd(1, u1.Pending.RequestID, TargetRef{Kind: TargetPlayer, PlayerID: "C"}))

		// A has no wine -> skipped; B asked first.
		if u2.Pending == nil || u2.Pending.Kind != PendingRescue || u2.Pending.ActorID != "B" || u2.Pending.Options.NeededHeal != 2 {
			t.Fatalf("expected B asked first with NeededHeal=2, got %+v", u2.Pending)
		}

		// Branch 1: B uses 1 wine (C becomes 0, still dying) -> B asked again (A11) -> B uses 2nd wine -> C recovers to 1!
		engConsec := mustTestEngine(t, eng.Snapshot())
		u3, err := engConsec.Apply("B", rescueWineCmd(2, u2.Pending.RequestID, "wn_b1"))
		if err != nil || u3.Pending == nil || u3.Pending.ActorID != "B" {
			t.Fatalf("A11: expected B asked again after 1st wine, got %+v err=%v", u3.Pending, err)
		}
		u4, err := engConsec.Apply("B", rescueWineCmd(3, u3.Pending.RequestID, "wn_b2"))
		if err != nil || u4.Pending != nil {
			t.Fatalf("expected C recovered after 2nd wine, got %+v err=%v", u4.Pending, err)
		}
		if engConsec.Snapshot().Players[2].HP != 1 || engConsec.Snapshot().Players[2].Life != LifeAlive {
			t.Fatalf("expected C alive at HP 1")
		}

		// Branch 2: B uses 1 wine then declines -> C has no wine (skipped) -> D asked -> D declines -> C dies! (T33)
		u3b, _ := eng.Apply("B", rescueWineCmd(2, u2.Pending.RequestID, "wn_b1"))
		u4b, err := eng.Apply("B", passRescueCmd(3, u3b.Pending.RequestID))
		if err != nil || u4b.Pending == nil || u4b.Pending.ActorID != "D" {
			t.Fatalf("expected D asked after B passes (C has no wine), got %+v err=%v", u4b.Pending, err)
		}
		u5b, err := eng.Apply("D", passRescueCmd(4, u4b.Pending.RequestID))
		if err != nil || u5b.Pending != nil {
			t.Fatalf("expected C to die after D passes, got %+v err=%v", u5b.Pending, err)
		}
		c := eng.Snapshot().Players[2]
		if c.Life != LifeDead || !hasEvent(u5b.Events, EventPlayerDied) {
			t.Fatalf("T33 failed: expected C DEAD, got %+v", c)
		}
	})
}

// T34 & T35: Multi-target pauses for rescue then resumes without re-damaging; disappeared resource skipped without redirecting to body.
func TestT34_T35_MultiTargetPauseResumeAndTargetSkipped(t *testing.T) {
	// T34: Boomerang hits B (HP 1 -> dying, rescues with own wine) and C (HP 4 -> 3).
	// Also tests T35: if B's wine was selected as 2nd target AND B consumed that wine to rescue themselves,
	// 2nd target is skipped (TargetSkipped) and does NOT hit B's body!
	p1 := makePlayer("p1", 4, 1, 1)
	p2 := makePlayer("p2", 1, 6, 2)
	p2.Counters[0].Wines = []Wine{{ID: "wn_b", AvailableFromAction: 1}}
	p3 := makePlayer("p3", 4, 0, 2)
	eng := mustTestEngine(t, makeBaseState(p1, p2, p3))

	u1, _ := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p3", 0}))
	// Select B body FIRST, then B's wine SECOND.
	u2, err := eng.Apply("p1", selectTargetsCmd(1, u1.Pending.RequestID,
		TargetRef{Kind: TargetPlayer, PlayerID: "p2"},
		TargetRef{Kind: TargetWine, PlayerID: "p2", ResourceID: "wn_b"},
	))
	if err != nil || u2.Pending == nil || u2.Pending.Kind != PendingRescue {
		t.Fatalf("expected pause on Rescue after 1st target, got %+v err=%v", u2.Pending, err)
	}

	// B rescues self using wn_b -> B recovers to HP 1 -> DamageBatch resumes to 2nd target (wn_b), which is now gone -> TargetSkipped!
	u3, err := eng.Apply("p2", rescueWineCmd(2, u2.Pending.RequestID, "wn_b"))
	if err != nil {
		t.Fatalf("rescue failed: %v", err)
	}
	if u3.Pending != nil {
		t.Fatalf("expected all targets finished, got %+v", u3.Pending)
	}
	b := eng.Snapshot().Players[1]
	if b.HP != 1 || b.Life != LifeAlive {
		t.Fatalf("T34/T35 failed: B must stay alive at HP 1 (not re-damaged, not redirected), got %+v", b)
	}
	if !hasEvent(u3.Events, EventTargetSkipped) {
		t.Fatalf("expected TargetSkipped for consumed wine wn_b, got %+v", u3.Events)
	}
}

// T38: Last survivor wins immediately; pending/stack cleared; further commands rejected with MATCH_FINISHED.
func TestT38_WinConditionAndFinishedLock(t *testing.T) {
	p1 := makePlayer("p1", 4, 4, 4)
	p2 := makePlayer("p2", 1, 0, 1)
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	u1, _ := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	u2, err := eng.Apply("p1", selectTargetsCmd(1, u1.Pending.RequestID, TargetRef{Kind: TargetPlayer, PlayerID: "p2"}))
	if err != nil {
		t.Fatalf("lethal attack failed: %v", err)
	}
	snap := eng.Snapshot()
	if snap.Status != MatchFinished || snap.Result == nil || snap.Result.WinnerID != "p1" || snap.Result.IsDraw {
		t.Fatalf("expected p1 victory, got status=%s result=%+v", snap.Status, snap.Result)
	}
	if snap.Pending != nil || len(snap.Stack) != 0 || !hasEvent(u2.Events, EventMatchFinished) {
		t.Fatalf("finished match must clear stack/pending and emit MatchFinished")
	}
	if _, err := eng.Apply("p1", endActionCmd(2)); ErrorCodeOf(err) != ErrMatchFinished {
		t.Fatalf("expected MATCH_FINISHED after match end, got %v", err)
	}
}

// T39: Save JSON snapshot during ATTACK_TARGETS and during RESCUE, restore, and verify identical outcome.
func TestT39_SaveAndRestoreMidPending(t *testing.T) {
	p1 := makePlayer("p1", 4, 4, 2)
	p2 := makePlayer("p2", 1, 6, 1)
	p2.Counters[0].Wines = []Wine{{ID: "wn_b", AvailableFromAction: 1}}
	p3 := makePlayer("p3", 4, 0, 1)
	engOrig := mustTestEngine(t, makeBaseState(p1, p2, p3))

	// Pause at ATTACK_TARGETS.
	u1, _ := engOrig.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p3", 0}))
	raw1, err := json.Marshal(engOrig.Snapshot())
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	var restoredState1 GameState
	if err := json.Unmarshal(raw1, &restoredState1); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	engRestored1, err := RestoreMatch(restoredState1, nil)
	if err != nil {
		t.Fatalf("RestoreMatch at ATTACK_TARGETS failed: %v", err)
	}

	// Both execute SELECT_TARGETS -> pause at RESCUE.
	sel := selectTargetsCmd(1, u1.Pending.RequestID, TargetRef{Kind: TargetPlayer, PlayerID: "p2"})
	u2Orig, _ := engOrig.Apply("p1", sel)
	u2Rest, err := engRestored1.Apply("p1", sel)
	if err != nil {
		t.Fatalf("restored select failed: %v", err)
	}
	if u2Orig.Pending.RequestID != u2Rest.Pending.RequestID {
		t.Fatalf("pending RequestID diverged: %s vs %s", u2Orig.Pending.RequestID, u2Rest.Pending.RequestID)
	}

	// Save & restore AGAIN mid-RESCUE.
	raw2, _ := json.Marshal(engRestored1.Snapshot())
	var restoredState2 GameState
	_ = json.Unmarshal(raw2, &restoredState2)
	engRestored2, err := RestoreMatch(restoredState2, nil)
	if err != nil {
		t.Fatalf("RestoreMatch at RESCUE failed: %v", err)
	}

	resc := rescueWineCmd(2, u2Orig.Pending.RequestID, "wn_b")
	if _, err := engOrig.Apply("p2", resc); err != nil {
		t.Fatalf("orig rescue failed: %v", err)
	}
	if _, err := engRestored2.Apply("p2", resc); err != nil {
		t.Fatalf("restored rescue failed: %v", err)
	}

	hOrig, _ := engOrig.Snapshot().CanonicalHash()
	hRest, _ := engRestored2.Snapshot().CanonicalHash()
	if hOrig != hRest {
		t.Fatalf("canonical hash diverged after mid-pending restore: %s vs %s", hOrig, hRest)
	}
}

// T40 & T42: Stale requestId, wrong actor, illegal targets (self, dead, fake resource, extra shield, duplicate).
func TestT40_T42_IllegalPendingAndTargetRejections(t *testing.T) {
	p1 := makePlayer("p1", 4, 1, 1)
	p2 := makePlayer("p2", 4, 0, 5)
	p2.Counters[1].Shield = &Shield{ID: "sh_real"}
	p2.ExtraShields = 2
	p3 := makePlayer("p3", 0, 1, 1)
	p3.Life = LifeDead
	eng := mustTestEngine(t, makeBaseState(p1, p2, p3))

	u1, _ := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	reqID := u1.Pending.RequestID
	beforeHash, _ := eng.Snapshot().CanonicalHash()

	badCmds := []struct {
		name     string
		actor    PlayerID
		cmd      Command
		wantCode ErrorCode
	}{
		{"wrong requestId", "p1", selectTargetsCmd(1, "req_wrong", TargetRef{Kind: TargetPlayer, PlayerID: "p2"}, TargetRef{Kind: TargetShield, PlayerID: "p2", ResourceID: "sh_real"}), ErrRequestExpired},
		{"wrong actor", "p2", selectTargetsCmd(1, reqID, TargetRef{Kind: TargetPlayer, PlayerID: "p2"}, TargetRef{Kind: TargetShield, PlayerID: "p2", ResourceID: "sh_real"}), ErrNotYourTurn},
		{"target self", "p1", selectTargetsCmd(1, reqID, TargetRef{Kind: TargetPlayer, PlayerID: "p1"}, TargetRef{Kind: TargetPlayer, PlayerID: "p2"}), ErrInvalidTarget},
		{"target dead", "p1", selectTargetsCmd(1, reqID, TargetRef{Kind: TargetPlayer, PlayerID: "p3"}, TargetRef{Kind: TargetPlayer, PlayerID: "p2"}), ErrInvalidTarget},
		{"fake resource ID", "p1", selectTargetsCmd(1, reqID, TargetRef{Kind: TargetShield, PlayerID: "p2", ResourceID: "extra_shield_1"}, TargetRef{Kind: TargetPlayer, PlayerID: "p2"}), ErrInvalidTarget},
		{"duplicate target", "p1", selectTargetsCmd(1, reqID, TargetRef{Kind: TargetPlayer, PlayerID: "p2"}, TargetRef{Kind: TargetPlayer, PlayerID: "p2"}), ErrDuplicateTarget},
		{"player with resourceId", "p1", selectTargetsCmd(1, reqID, TargetRef{Kind: TargetPlayer, PlayerID: "p2", ResourceID: "sh_real"}, TargetRef{Kind: TargetShield, PlayerID: "p2", ResourceID: "sh_real"}), ErrInvalidTarget},
		{"touch during pending", "p1", touchCmd(1, CounterRef{"p1", 1}, CounterRef{"p2", 0}), ErrPendingActionRequired},
	}

	for _, tc := range badCmds {
		if _, err := eng.Apply(tc.actor, tc.cmd); ErrorCodeOf(err) != tc.wantCode {
			t.Fatalf("%s: got %v (%s), want %s", tc.name, err, ErrorCodeOf(err), tc.wantCode)
		}
		afterHash, _ := eng.Snapshot().CanonicalHash()
		if afterHash != beforeHash {
			t.Fatalf("%s: state mutated on rejected command!", tc.name)
		}
	}

	// Resolve cleanly, then verify replaying old requestId fails with REQUEST_EXPIRED (T40).
	if _, err := eng.Apply("p1", selectTargetsCmd(1, reqID,
		TargetRef{Kind: TargetPlayer, PlayerID: "p2"},
		TargetRef{Kind: TargetShield, PlayerID: "p2", ResourceID: "sh_real"},
	)); err != nil {
		t.Fatalf("valid resolution failed: %v", err)
	}
	if _, err := eng.Apply("p1", selectTargetsCmd(2, reqID, TargetRef{Kind: TargetPlayer, PlayerID: "p2"})); ErrorCodeOf(err) != ErrRequestExpired {
		t.Fatalf("expected REQUEST_EXPIRED for old requestId after completion, got %v", err)
	}
}

// T44: Sniper (5,8) grants shield before attack; invalid self-target rejected without re-granting shield.
func TestT44_SniperShieldNotRegeneratedOnInvalidTarget(t *testing.T) {
	p1 := makePlayer("p1", 4, 3, 8)
	p2 := makePlayer("p2", 4, 2, 1)
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	u1, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("touch failed: %v", err)
	}
	shieldID := eng.Snapshot().Players[0].Counters[0].Shield.ID
	if shieldID == "" {
		t.Fatalf("expected shield granted before sniper target choice")
	}

	// Invalid self-target rejected.
	if _, err := eng.Apply("p1", selectTargetsCmd(1, u1.Pending.RequestID, TargetRef{Kind: TargetPlayer, PlayerID: "p1"})); ErrorCodeOf(err) != ErrInvalidTarget {
		t.Fatalf("expected INVALID_TARGET for self on Sniper, got %v", err)
	}
	// Valid opponent target succeeds and does NOT emit another ShieldGranted.
	u2, err := eng.Apply("p1", selectTargetsCmd(1, u1.Pending.RequestID, TargetRef{Kind: TargetPlayer, PlayerID: "p2"}))
	if err != nil {
		t.Fatalf("valid sniper target failed: %v", err)
	}
	if hasEvent(u2.Events, EventShieldGranted) {
		t.Fatalf("must NOT re-grant shield on SELECT_TARGETS")
	}
	if eng.Snapshot().Players[0].Counters[0].Shield.ID != shieldID {
		t.Fatalf("shield ID changed unexpectedly")
	}
	if eng.Snapshot().Players[1].HP != 2 {
		t.Fatalf("expected p2 HP=2 after Sniper 2 dmg, got %d", eng.Snapshot().Players[1].HP)
	}
}

// T45: Current player dies from Bull Charge self-hit while 2 other players survive -> advances cleanly to next alive seat.
func TestT45_CurrentPlayerDiesSelfHitAdvancesTurn(t *testing.T) {
	cfg := DefaultRuleConfig()
	cfg.BullHealAmount = 0 // Allow 1 HP player to die from self-hit to test A12/T45 directly.
	p1 := makePlayer("p1", 1, 6, 6)
	p2 := makePlayer("p2", 4, 0, 1)
	p3 := makePlayer("p3", 4, 1, 1)
	st := makeBaseState(p1, p2, p3)
	st.RuleConfig = cfg
	eng := mustTestEngine(t, st)

	u1, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("touch failed: %v", err)
	}
	// p1 hits self -> HP 0 -> no wines -> p1 dies -> match continues -> auto-advances to p2's ACTION phase!
	u2, err := eng.Apply("p1", selectTargetsCmd(1, u1.Pending.RequestID, TargetRef{Kind: TargetPlayer, PlayerID: "p1"}))
	if err != nil {
		t.Fatalf("bull self-hit failed: %v", err)
	}
	snap := eng.Snapshot()
	if snap.Status != MatchRunning {
		t.Fatalf("match should still be running with 2 survivors")
	}
	if snap.Players[0].Life != LifeDead {
		t.Fatalf("p1 should be DEAD")
	}
	if snap.Players[snap.TurnIndex].ID != "p2" || snap.Phase != PhaseAction {
		t.Fatalf("expected turn advanced to p2 ACTION, got %s %s", snap.Players[snap.TurnIndex].ID, snap.Phase)
	}
	if !hasEvent(u2.Events, EventPlayerDied) || !hasEvent(u2.Events, EventTurnStarted) {
		t.Fatalf("expected PlayerDied and TurnStarted events")
	}
}

// Property test: 60 deterministic random legal 2/3/4-player matches exercising all M2 paths & invariants.
func TestRandomLegalMatches_DeterminismAndInvariants(t *testing.T) {
	for seed := uint64(1); seed <= 60; seed++ {
		playerCount := int(seed%3) + 2 // 2, 3, or 4 players
		h1, steps1 := runRandomMatch(t, seed, playerCount, 250)
		h2, steps2 := runRandomMatch(t, seed, playerCount, 250)
		if h1 != h2 || steps1 != steps2 {
			t.Fatalf("seed %d (%d players) non-deterministic: (%s,%d) vs (%s,%d)", seed, playerCount, h1, steps1, h2, steps2)
		}
	}
}

func runRandomMatch(t *testing.T, seed uint64, playerCount int, maxCommands int) (string, int) {
	t.Helper()
	players := make([]PlayerConfig, playerCount)
	for i := 0; i < playerCount; i++ {
		players[i] = PlayerConfig{
			ID:   PlayerID(fmt.Sprintf("p%d", i+1)),
			Name: fmt.Sprintf("Player %d", i+1),
		}
	}
	eng, err := NewMatch(MatchConfig{
		MatchID: fmt.Sprintf("sim-%d", seed),
		Players: players,
	}, seed)
	if err != nil {
		t.Fatalf("NewMatch failed: %v", err)
	}

	rng := newRNGState(seed ^ 0x55aa55aa)
	steps := 0
	for steps < maxCommands {
		snap := eng.Snapshot()
		if snap.Status == MatchFinished {
			break
		}
		var actor PlayerID
		var cmd Command
		cmd.MatchID = snap.MatchID
		cmd.ExpectedVersion = snap.Version
		cmd.CommandID = fmt.Sprintf("sim-cmd-%d", steps)

		if snap.Pending != nil {
			actor = snap.Pending.ActorID
			p := snap.Pending
			switch p.Kind {
			case PendingAttackTargets:
				cmd.Kind = CmdSelectTargets
				k := p.Options.MaxTargets
				if k > len(p.Options.ValidTargets) {
					k = len(p.Options.ValidTargets)
				}
				pool := append([]TargetRef(nil), p.Options.ValidTargets...)
				chosen := make([]TargetRef, 0, k)
				for i := 0; i < k; i++ {
					idx := rng.Intn(len(pool))
					chosen = append(chosen, pool[idx])
					pool = append(pool[:idx], pool[idx+1:]...)
				}
				cmd.SelectTargets = &SelectTargetsPayload{RequestID: p.RequestID, Targets: chosen}
			case PendingSplitDamage:
				cmd.Kind = CmdAllocateDamage
				valid := p.Options.ValidTargets
				if len(valid) >= 2 && rng.Intn(2) == 0 {
					i1 := rng.Intn(len(valid))
					i2 := (i1 + 1 + rng.Intn(len(valid)-1)) % len(valid)
					cmd.AllocateDamage = &AllocateDamagePayload{
						RequestID: p.RequestID,
						Allocations: []DamageAllocation{
							{Target: valid[i1], Amount: 1},
							{Target: valid[i2], Amount: 1},
						},
					}
				} else {
					idx := rng.Intn(len(valid))
					cmd.AllocateDamage = &AllocateDamagePayload{
						RequestID: p.RequestID,
						Allocations: []DamageAllocation{
							{Target: valid[idx], Amount: p.Options.TotalDamage},
						},
					}
				}
			case PendingSwapCounter:
				cmd.Kind = CmdSelectCounter
				idx := rng.Intn(len(p.Options.ValidCounters))
				cmd.SelectCounter = &SelectCounterPayload{RequestID: p.RequestID, Counter: p.Options.ValidCounters[idx]}
			case PendingRescue:
				if rng.Intn(3) != 0 && len(p.Options.AvailableWines) > 0 {
					cmd.Kind = CmdRescueWine
					idx := rng.Intn(len(p.Options.AvailableWines))
					cmd.RescueWine = &RescueWinePayload{RequestID: p.RequestID, WineID: p.Options.AvailableWines[idx]}
				} else {
					cmd.Kind = CmdPassRescue
					cmd.PassRescue = &PassRescuePayload{RequestID: p.RequestID}
				}
			default:
				t.Fatalf("unexpected pending kind %s", p.Kind)
			}
		} else {
			actor = snap.Players[snap.TurnIndex].ID
			la := eng.LegalActions(actor)
			if len(la.UsableWines) > 0 && rng.Intn(2) == 0 {
				cmd.Kind = CmdUseWine
				cmd.UseWine = &UseWinePayload{WineID: la.UsableWines[0]}
			} else if la.CanTouch {
				opt := la.TouchOptions[rng.Intn(len(la.TouchOptions))]
				cmd.Kind = CmdTouch
				cmd.Touch = &TouchPayload{Source: opt.Source, Target: opt.Target}
			} else if la.CanEndAction {
				cmd.Kind = CmdEndAction
			} else {
				t.Fatalf("no legal action for actor %s in running match", actor)
			}
		}

		if _, err := eng.Apply(actor, cmd); err != nil {
			t.Fatalf("seed %d step %d (%s by %s) failed: %v", seed, steps, cmd.Kind, actor, err)
		}
		steps++
	}
	h, err := eng.Snapshot().CanonicalHash()
	if err != nil {
		t.Fatalf("hash failed: %v", err)
	}
	return h, steps
}

// FuzzRandomLegalMatches fuzzes random seeds and player counts to guarantee zero panics and invariant preservation.
func FuzzRandomLegalMatches(f *testing.F) {
	f.Add(uint64(1), uint8(2))
	f.Add(uint64(42), uint8(3))
	f.Add(uint64(999), uint8(4))
	f.Fuzz(func(t *testing.T, seed uint64, pc uint8) {
		playerCount := int(pc%3) + 2
		runRandomMatch(t, seed, playerCount, 120)
	})
}

func TestPendingViewRedactionAndValidationBranches(t *testing.T) {
	p1 := makePlayer("p1", 4, 9, 2)
	p2 := makePlayer("p2", 4, 0, 5)
	eng := mustTestEngine(t, makeBaseState(p1, p2))

	u1, err := eng.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil || u1.Pending == nil || u1.Pending.Kind != PendingSwapCounter {
		t.Fatalf("expected PendingSwapCounter, got %+v err=%v", u1.Pending, err)
	}
	// Non-responder p2 sees pending actor/kind, but does not receive actionable ValidCounters.
	v2 := eng.ViewFor("p2")
	if v2.Pending == nil || len(v2.Pending.Options.ValidCounters) != 0 || v2.LegalActions.PendingAction {
		t.Fatalf("non-responder view should redact actionable options: %+v", v2.Pending)
	}
	// Responder p1 sees LegalActions.PendingAction == true.
	v1 := eng.ViewFor("p1")
	if !v1.LegalActions.PendingAction || len(v1.Pending.Options.ValidCounters) != 2 {
		t.Fatalf("responder view should expose valid counters: %+v", v1.Pending)
	}
	// Wrong counter (self) rejected.
	if _, err := eng.Apply("p1", selectCounterCmd(1, u1.Pending.RequestID, CounterRef{"p1", 1})); ErrorCodeOf(err) != ErrInvalidCounter {
		t.Fatalf("expected INVALID_COUNTER for self swap, got %v", err)
	}
	// Wrong actor rejected.
	if _, err := eng.Apply("p2", selectCounterCmd(1, u1.Pending.RequestID, CounterRef{"p2", 0})); ErrorCodeOf(err) != ErrNotYourTurn {
		t.Fatalf("expected NOT_YOUR_TURN, got %v", err)
	}
	// Wrong requestId rejected.
	if _, err := eng.Apply("p1", selectCounterCmd(1, "req_bad", CounterRef{"p2", 0})); ErrorCodeOf(err) != ErrRequestExpired {
		t.Fatalf("expected REQUEST_EXPIRED, got %v", err)
	}
	// Wrong command kind during SWAP_COUNTER rejected.
	if _, err := eng.Apply("p1", passRescueCmd(1, u1.Pending.RequestID)); ErrorCodeOf(err) != ErrPendingActionRequired {
		t.Fatalf("expected PENDING_ACTION_REQUIRED for PASS_RESCUE during SWAP_COUNTER, got %v", err)
	}

	// Rescue validation branches (wrong actor, wrong requestId, non-existent wine).
	r1 := makePlayer("p1", 4, 4, 2)
	r2 := makePlayer("p2", 1, 6, 1)
	r2.Counters[0].Wines = []Wine{{ID: "wn_real", AvailableFromAction: 1}}
	r3 := makePlayer("p3", 4, 0, 1)
	engR := mustTestEngine(t, makeBaseState(r1, r2, r3))
	ru1, _ := engR.Apply("p1", touchCmd(0, CounterRef{"p1", 0}, CounterRef{"p3", 0}))
	ru2, _ := engR.Apply("p1", selectTargetsCmd(1, ru1.Pending.RequestID, TargetRef{Kind: TargetPlayer, PlayerID: "p2"}))
	reqR := ru2.Pending.RequestID

	if _, err := engR.Apply("p1", rescueWineCmd(2, reqR, "wn_real")); ErrorCodeOf(err) != ErrNotYourTurn {
		t.Fatalf("expected NOT_YOUR_TURN for wrong rescue actor, got %v", err)
	}
	if _, err := engR.Apply("p2", rescueWineCmd(2, "req_wrong", "wn_real")); ErrorCodeOf(err) != ErrRequestExpired {
		t.Fatalf("expected REQUEST_EXPIRED for wrong rescue requestId, got %v", err)
	}
	if _, err := engR.Apply("p2", rescueWineCmd(2, reqR, "wn_fake")); ErrorCodeOf(err) != ErrResourceNotFound {
		t.Fatalf("expected RESOURCE_NOT_FOUND for fake wine, got %v", err)
	}
	if _, err := engR.Apply("p1", passRescueCmd(2, reqR)); ErrorCodeOf(err) != ErrNotYourTurn {
		t.Fatalf("expected NOT_YOUR_TURN for wrong pass actor, got %v", err)
	}
	if _, err := engR.Apply("p2", passRescueCmd(2, "req_wrong")); ErrorCodeOf(err) != ErrRequestExpired {
		t.Fatalf("expected REQUEST_EXPIRED for wrong pass requestId, got %v", err)
	}
}
