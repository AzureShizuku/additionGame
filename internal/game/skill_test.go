package game

import "testing"

// Dev-mode test skill #1: grants +1 touch budget on ACTION start (never shipped as formal character).
type testExtraTouchSkill struct{}

func (testExtraTouchSkill) ID() string        { return "test_extra_touch" }
func (testExtraTouchSkill) Priority() int     { return 10 }
func (testExtraTouchSkill) Hooks() []HookPoint { return []HookPoint{HookOnActionStart} }
func (testExtraTouchSkill) Evaluate(ctx ReadOnlyContext, hook HookPoint) (SkillPlan, error) {
	// Mutating ctx.State must NOT affect authoritative engine state (defensive copy verification).
	ctx.State.Players[0].HP = 999
	return SkillPlan{
		Triggered:        true,
		TouchBudgetDelta: 1,
		Note:             "dev_test_extra_touch",
	}, nil
}

// Dev-mode test skill #2: reduces incoming body damage by 1 (min 0).
type testIronSkinSkill struct{}

func (testIronSkinSkill) ID() string        { return "test_iron_skin" }
func (testIronSkinSkill) Priority() int     { return 20 }
func (testIronSkinSkill) Hooks() []HookPoint { return []HookPoint{HookBeforeDamage} }
func (testIronSkinSkill) Evaluate(ctx ReadOnlyContext, hook HookPoint) (SkillPlan, error) {
	if ctx.IncomingDmg > 0 {
		return SkillPlan{
			Triggered:   true,
			DamageDelta: -1,
			Note:        "dev_test_iron_skin",
		}, nil
	}
	return SkillPlan{}, nil
}

// T43: Test skills adjust touch budget and reduce damage through hooks without bypassing invariants.
func TestT43_SkillHooksBudgetAndDamageReduction(t *testing.T) {
	cfg := DefaultRuleConfig()
	reg := DefaultRegistry(cfg)
	reg.RegisterSkill("dev_double_touch", testExtraTouchSkill{})
	reg.RegisterSkill("dev_iron_skin", testIronSkinSkill{})

	p1 := makePlayer("p1", 4, 4, 4)
	p1.CharacterID = "dev_double_touch"
	p2 := makePlayer("p2", 4, 0, 2)
	p2.CharacterID = "dev_iron_skin"

	st := makeBaseState(p1, p2)
	st.TurnIndex = 1 // Start on p2's turn so when p2 ends, p1 enters PREPARE -> ACTION triggering OnActionStart!
	eng, err := RestoreMatch(st, reg)
	if err != nil {
		t.Fatalf("RestoreMatch failed: %v", err)
	}

	// p2 touches p1's 4 with 2 -> 6 (wine), ends turn -> p1 enters ACTION with TouchBudget = 2!
	if _, err := eng.Apply("p2", touchCmd(0, CounterRef{"p2", 1}, CounterRef{"p1", 0})); err != nil {
		t.Fatalf("p2 touch failed: %v", err)
	}
	updEnd, err := eng.Apply("p2", endActionCmd(1))
	if err != nil {
		t.Fatalf("p2 end failed: %v", err)
	}
	if !hasEvent(updEnd.Events, EventSkillTriggered) {
		t.Fatalf("expected SkillTriggered on p1 action start")
	}
	snap := eng.Snapshot()
	if snap.TouchBudget != 2 {
		t.Fatalf("expected p1 TouchBudget=2 from test_extra_touch, got %d", snap.TouchBudget)
	}
	if snap.Players[0].HP != 4 {
		t.Fatalf("skill mutating ReadOnlyContext must NOT affect real state, got HP=%d", snap.Players[0].HP)
	}

	// p1 first touch: 4 + 0 = 4 -> Dual Blades (2 dmg) targeting p2 (who has test_iron_skin -> reduced to 1 dmg!).
	u1, err := eng.Apply("p1", touchCmd(2, CounterRef{"p1", 0}, CounterRef{"p2", 0}))
	if err != nil {
		t.Fatalf("p1 first touch failed: %v", err)
	}
	u2, err := eng.Apply("p1", selectTargetsCmd(3, u1.Pending.RequestID, TargetRef{Kind: TargetPlayer, PlayerID: "p2"}))
	if err != nil {
		t.Fatalf("p1 attack failed: %v", err)
	}
	if eng.Snapshot().Players[1].HP != 3 {
		t.Fatalf("expected p2 HP=3 (2 dmg reduced by 1 via test_iron_skin), got %d", eng.Snapshot().Players[1].HP)
	}
	if !hasEvent(u2.Events, EventSkillTriggered) {
		t.Fatalf("expected SkillTriggered for test_iron_skin")
	}

	// Because p1 has TouchBudget=2 and TouchUsed=1, p1 cannot END_ACTION yet and CAN perform a 2nd touch!
	if _, err := eng.Apply("p1", endActionCmd(4)); ErrorCodeOf(err) != ErrTouchRequired {
		t.Fatalf("expected TOUCH_REQUIRED with 1/2 touches used, got %v", err)
	}
	if _, err := eng.Apply("p1", touchCmd(4, CounterRef{"p1", 0}, CounterRef{"p2", 0})); err != nil {
		t.Fatalf("p1 second touch should succeed with TouchBudget=2, got %v", err)
	}
}
