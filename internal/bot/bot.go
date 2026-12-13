package bot

import (
	"fmt"
	"sort"

	"additiongame/internal/game"
)

// Difficulty selects the bot decision policy (Section 10).
type Difficulty string

const (
	DifficultyEasy   Difficulty = "easy"
	DifficultyNormal Difficulty = "normal"
)

// HeuristicWeights holds tunable scoring weights for Normal difficulty (Section 10).
type HeuristicWeights struct {
	DamageWeight          float64
	IgnoreShieldBonus     float64
	MultiTargetBonus      float64
	ShieldGainWeight      float64
	ExtraShieldGainWeight float64
	WineGainWeight        float64
	HealWeight            float64
	HookSwapWeight        float64
	ZeroRetentionBonus    float64
	LethalBonus           float64
	LowHPTargetBonus      float64
	ResourceDestroyWeight float64
}

func DefaultWeights() HeuristicWeights {
	return HeuristicWeights{
		DamageWeight:          12.0,
		IgnoreShieldBonus:     6.0,
		MultiTargetBonus:      5.0,
		ShieldGainWeight:      8.0,
		ExtraShieldGainWeight: 10.0,
		WineGainWeight:        7.0,
		HealWeight:            9.0,
		HookSwapWeight:        5.0,
		ZeroRetentionBonus:    1.5,
		LethalBonus:           25.0,
		LowHPTargetBonus:      6.0,
		ResourceDestroyWeight: 7.5,
	}
}

// ChooseAction computes a legal Command for actor given only the read-only GameView and deterministic RNG.
func ChooseAction(view game.GameView, actor game.PlayerID, diff Difficulty, rng *game.RNGState, cmdID string) (game.Command, error) {
	cmd := game.Command{
		CommandID:       cmdID,
		MatchID:         view.MatchID,
		ExpectedVersion: view.Version,
	}

	if view.Status != game.MatchRunning {
		return cmd, fmt.Errorf("match is not running")
	}

	if view.Pending != nil {
		if view.Pending.ActorID != actor {
			return cmd, fmt.Errorf("pending action belongs to %s, not %s", view.Pending.ActorID, actor)
		}
		return choosePendingAction(view, actor, diff, rng, cmd)
	}

	la := view.LegalActions
	if len(la.UsableWines) > 0 {
		// In Normal mode, drink wine proactively when HP < MaxHP; in Easy mode, 50% chance.
		if diff == DifficultyNormal || rng.Intn(2) == 0 {
			cmd.Kind = game.CmdUseWine
			cmd.UseWine = &game.UseWinePayload{WineID: la.UsableWines[0]}
			return cmd, nil
		}
	}

	if la.CanTouch && len(la.TouchOptions) > 0 {
		opt := chooseTouchOption(view, actor, la.TouchOptions, diff, rng)
		cmd.Kind = game.CmdTouch
		cmd.Touch = &game.TouchPayload{Source: opt.Source, Target: opt.Target}
		return cmd, nil
	}

	if la.CanEndAction {
		cmd.Kind = game.CmdEndAction
		return cmd, nil
	}

	return cmd, fmt.Errorf("no legal action available for actor %s", actor)
}

// ChooseTimeoutFallback returns a fast, deterministic legal command for server timeout enforcement (Section 9.3).
// On rescue timeout it always declines; on pending choices it picks valid deterministic options;
// on action phase it performs a mandatory touch if needed, otherwise ends action.
func ChooseTimeoutFallback(view game.GameView, actor game.PlayerID, cmdID string) (game.Command, error) {
	cmd := game.Command{
		CommandID:       cmdID,
		MatchID:         view.MatchID,
		ExpectedVersion: view.Version,
	}
	if view.Pending != nil {
		p := view.Pending
		switch p.Kind {
		case game.PendingRescue:
			cmd.Kind = game.CmdPassRescue
			cmd.PassRescue = &game.PassRescuePayload{RequestID: p.RequestID}
			return cmd, nil
		case game.PendingAttackTargets:
			k := p.Options.MinTargets
			if k <= 0 {
				k = 1
			}
			if k > len(p.Options.ValidTargets) {
				k = len(p.Options.ValidTargets)
			}
			cmd.Kind = game.CmdSelectTargets
			cmd.SelectTargets = &game.SelectTargetsPayload{
				RequestID: p.RequestID,
				Targets:   append([]game.TargetRef(nil), p.Options.ValidTargets[:k]...),
			}
			return cmd, nil
		case game.PendingSplitDamage:
			cmd.Kind = game.CmdAllocateDamage
			cmd.AllocateDamage = &game.AllocateDamagePayload{
				RequestID: p.RequestID,
				Allocations: []game.DamageAllocation{
					{Target: p.Options.ValidTargets[0], Amount: p.Options.TotalDamage},
				},
			}
			return cmd, nil
		case game.PendingSwapCounter:
			cmd.Kind = game.CmdSelectCounter
			cmd.SelectCounter = &game.SelectCounterPayload{
				RequestID: p.RequestID,
				Counter:   p.Options.ValidCounters[0],
			}
			return cmd, nil
		}
	}
	if view.LegalActions.CanTouch && len(view.LegalActions.TouchOptions) > 0 {
		opt := view.LegalActions.TouchOptions[0]
		cmd.Kind = game.CmdTouch
		cmd.Touch = &game.TouchPayload{Source: opt.Source, Target: opt.Target}
		return cmd, nil
	}
	if view.LegalActions.CanEndAction {
		cmd.Kind = game.CmdEndAction
		return cmd, nil
	}
	return cmd, fmt.Errorf("no timeout fallback action available for %s", actor)
}

func choosePendingAction(view game.GameView, actor game.PlayerID, diff Difficulty, rng *game.RNGState, cmd game.Command) (game.Command, error) {
	p := view.Pending
	w := DefaultWeights()

	switch p.Kind {
	case game.PendingRescue:
		// Free-for-all: always prioritize self-rescue; never treat other players as implicit allies.
		if p.Options.DyingPlayerID == actor && len(p.Options.AvailableWines) > 0 {
			cmd.Kind = game.CmdRescueWine
			cmd.RescueWine = &game.RescueWinePayload{
				RequestID: p.RequestID,
				WineID:    p.Options.AvailableWines[0],
			}
			return cmd, nil
		}
		// Do not waste wine rescuing opponents in free-for-all (Easy has small random chance).
		if diff == DifficultyEasy && len(p.Options.AvailableWines) > 0 && rng.Intn(8) == 0 {
			cmd.Kind = game.CmdRescueWine
			cmd.RescueWine = &game.RescueWinePayload{
				RequestID: p.RequestID,
				WineID:    p.Options.AvailableWines[0],
			}
			return cmd, nil
		}
		cmd.Kind = game.CmdPassRescue
		cmd.PassRescue = &game.PassRescuePayload{RequestID: p.RequestID}
		return cmd, nil

	case game.PendingAttackTargets:
		k := p.Options.MaxTargets
		if k > len(p.Options.ValidTargets) {
			k = len(p.Options.ValidTargets)
		}
		if diff == DifficultyEasy {
			pool := append([]game.TargetRef(nil), p.Options.ValidTargets...)
			chosen := make([]game.TargetRef, 0, k)
			for i := 0; i < k; i++ {
				idx := rng.Intn(len(pool))
				chosen = append(chosen, pool[idx])
				pool = append(pool[:idx], pool[idx+1:]...)
			}
			cmd.Kind = game.CmdSelectTargets
			cmd.SelectTargets = &game.SelectTargetsPayload{RequestID: p.RequestID, Targets: chosen}
			return cmd, nil
		}
		ranked := rankTargets(view, actor, p.Options.ValidTargets, p.Options.TotalDamage, p.Options.EffectID, w)
		cmd.Kind = game.CmdSelectTargets
		cmd.SelectTargets = &game.SelectTargetsPayload{
			RequestID: p.RequestID,
			Targets:   ranked[:k],
		}
		return cmd, nil

	case game.PendingSplitDamage:
		valid := p.Options.ValidTargets
		if diff == DifficultyEasy {
			if len(valid) >= 2 && rng.Intn(2) == 0 {
				i1 := rng.Intn(len(valid))
				i2 := (i1 + 1 + rng.Intn(len(valid)-1)) % len(valid)
				cmd.Kind = game.CmdAllocateDamage
				cmd.AllocateDamage = &game.AllocateDamagePayload{
					RequestID: p.RequestID,
					Allocations: []game.DamageAllocation{
						{Target: valid[i1], Amount: 1},
						{Target: valid[i2], Amount: 1},
					},
				}
				return cmd, nil
			}
			idx := rng.Intn(len(valid))
			cmd.Kind = game.CmdAllocateDamage
			cmd.AllocateDamage = &game.AllocateDamagePayload{
				RequestID: p.RequestID,
				Allocations: []game.DamageAllocation{
					{Target: valid[idx], Amount: p.Options.TotalDamage},
				},
			}
			return cmd, nil
		}
		ranked := rankTargets(view, actor, valid, p.Options.TotalDamage, p.Options.EffectID, w)
		// Concentrate 2 damage on top player target if it can deal real HP damage; otherwise split if 2 targets exist.
		if ranked[0].Kind == game.TargetPlayer || len(ranked) == 1 {
			cmd.Kind = game.CmdAllocateDamage
			cmd.AllocateDamage = &game.AllocateDamagePayload{
				RequestID: p.RequestID,
				Allocations: []game.DamageAllocation{
					{Target: ranked[0], Amount: p.Options.TotalDamage},
				},
			}
		} else {
			cmd.Kind = game.CmdAllocateDamage
			cmd.AllocateDamage = &game.AllocateDamagePayload{
				RequestID: p.RequestID,
				Allocations: []game.DamageAllocation{
					{Target: ranked[0], Amount: 1},
					{Target: ranked[1], Amount: 1},
				},
			}
		}
		return cmd, nil

	case game.PendingSwapCounter:
		valid := p.Options.ValidCounters
		if diff == DifficultyEasy {
			cmd.Kind = game.CmdSelectCounter
			cmd.SelectCounter = &game.SelectCounterPayload{
				RequestID: p.RequestID,
				Counter:   valid[rng.Intn(len(valid))],
			}
			return cmd, nil
		}
		best := valid[0]
		bestScore := -1e9
		for _, c := range valid {
			sc := scoreSwapCounter(view, c)
			if sc > bestScore {
				bestScore = sc
				best = c
			}
		}
		cmd.Kind = game.CmdSelectCounter
		cmd.SelectCounter = &game.SelectCounterPayload{
			RequestID: p.RequestID,
			Counter:   best,
		}
		return cmd, nil
	}

	return cmd, fmt.Errorf("unsupported pending kind %s", p.Kind)
}

func chooseTouchOption(view game.GameView, actor game.PlayerID, opts []game.TouchOption, diff Difficulty, rng *game.RNGState) game.TouchOption {
	if diff == DifficultyEasy || len(opts) == 1 {
		return opts[rng.Intn(len(opts))]
	}
	cfg := game.DefaultRuleConfig()
	reg := game.DefaultRegistry(cfg)
	w := DefaultWeights()

	var self *game.PlayerView
	for i := range view.Players {
		if view.Players[i].ID == actor {
			self = &view.Players[i]
			break
		}
	}
	if self == nil {
		return opts[0]
	}

	bestOpt := opts[0]
	bestScore := -1e9
	for _, opt := range opts {
		var dstPlayer *game.PlayerView
		for i := range view.Players {
			if view.Players[i].ID == opt.Target.PlayerID {
				dstPlayer = &view.Players[i]
				break
			}
		}
		if dstPlayer == nil {
			continue
		}
		before := self.Counters[opt.Source.Index].Value
		targetVal := dstPlayer.Counters[opt.Target.Index].Value
		after := (before + targetVal) % 10

		nextCounters := [2]int{self.Counters[0].Value, self.Counters[1].Value}
		nextCounters[opt.Source.Index] = after
		effects := reg.ResolveTriggeredEffects(nextCounters, after, cfg)

		score := 0.0
		// Penalize losing existing shield/wine if leaving 5 or 6.
		if before != after {
			if before == 5 && self.Counters[opt.Source.Index].Shield != nil {
				score -= w.ShieldGainWeight * 0.7
			}
			if before == 6 && len(self.Counters[opt.Source.Index].Wines) > 0 {
				score -= w.WineGainWeight * float64(len(self.Counters[opt.Source.Index].Wines)) * 0.8
			}
		}
		if after == 0 {
			score += w.ZeroRetentionBonus
		}

		for _, ef := range effects {
			switch ef.Kind {
			case game.EffectDamage, game.EffectSplit:
				score += float64(ef.Damage) * w.DamageWeight
				if ef.IgnoreShield {
					score += w.IgnoreShieldBonus
				}
				if ef.MaxTargets > 1 {
					score += w.MultiTargetBonus
				}
			case game.EffectShield:
				if self.Counters[opt.Source.Index].Shield == nil || before != 5 {
					score += w.ShieldGainWeight
				}
			case game.EffectWine:
				score += w.WineGainWeight
				if self.HP <= 2 {
					score += 4.0
				}
			case game.EffectFortress:
				score += w.ExtraShieldGainWeight + w.ShieldGainWeight
			case game.EffectBull:
				missing := self.MaxHP - self.HP
				if missing > 2 {
					missing = 2
				}
				score += float64(missing)*w.HealWeight + w.DamageWeight
			case game.EffectSwap:
				score += w.HookSwapWeight
			}
		}

		// Tiny deterministic tie-breaker.
		score += float64(rng.Intn(100)) * 0.001
		if score > bestScore {
			bestScore = score
			bestOpt = opt
		}
	}
	return bestOpt
}

func rankTargets(view game.GameView, actor game.PlayerID, targets []game.TargetRef, dmg int, effectID string, w HeuristicWeights) []game.TargetRef {
	ignoreShield := effectID == "combo_2_2" || effectID == "combo_6_8"
	type scored struct {
		t game.TargetRef
		s float64
	}
	list := make([]scored, 0, len(targets))
	for _, t := range targets {
		sc := 0.0
		if t.PlayerID == actor {
			// Strongly avoid hitting self unless forced.
			sc -= 100.0
		}
		var owner *game.PlayerView
		for i := range view.Players {
			if view.Players[i].ID == t.PlayerID {
				owner = &view.Players[i]
				break
			}
		}
		if owner != nil {
			switch t.Kind {
			case game.TargetPlayer:
				shields := owner.ExtraShields
				for ci := 0; ci < 2; ci++ {
					if owner.Counters[ci].Shield != nil {
						shields++
					}
				}
				effDmg := dmg
				if !ignoreShield {
					effDmg -= shields
					if effDmg < 0 {
						effDmg = 0
					}
				}
				sc += float64(effDmg) * w.DamageWeight
				if effDmg > 0 && owner.HP-effDmg <= 0 {
					sc += w.LethalBonus
				}
				sc += float64(owner.MaxHP-owner.HP) * (w.LowHPTargetBonus / 2.0)
				if effDmg == 0 {
					// Still strips shields.
					sc += float64(dmg) * 4.0
				}
			case game.TargetShield:
				sc += w.ResourceDestroyWeight
			case game.TargetWine:
				sc += w.ResourceDestroyWeight + 1.5
				if owner.HP <= 2 {
					sc += 4.0
				}
			}
		}
		list = append(list, scored{t: t, s: sc})
	}
	sort.SliceStable(list, func(i, j int) bool {
		return list[i].s > list[j].s
	})
	out := make([]game.TargetRef, len(list))
	for i := range list {
		out[i] = list[i].t
	}
	return out
}

func scoreSwapCounter(view game.GameView, ref game.CounterRef) float64 {
	for _, p := range view.Players {
		if p.ID == ref.PlayerID {
			c := p.Counters[ref.Index]
			sc := 0.0
			if c.Value == 5 {
				sc += 12.0 // Swapping into 5 grants us a shield and strips theirs!
			}
			if c.Shield != nil {
				sc += 8.0
			}
			if len(c.Wines) > 0 {
				sc += float64(len(c.Wines)) * 9.0 // Strips opponent's wines!
			}
			if c.Value == 8 || c.Value == 4 {
				sc += 3.0
			}
			return sc
		}
	}
	return 0
}
