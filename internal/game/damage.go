package game

// enumerateValidTargets returns all legal TargetRefs in deterministic seat/counter/resource order.
// Extra shields are never directly targetable (Section 3.5).
func enumerateValidTargets(s *GameState, actorID PlayerID, allowSelf bool) []TargetRef {
	var out []TargetRef
	for _, p := range s.Players {
		if p.Life != LifeAlive {
			continue
		}
		if !allowSelf && p.ID == actorID {
			continue
		}
		out = append(out, TargetRef{
			Kind:     TargetPlayer,
			PlayerID: p.ID,
		})
		for ci := 0; ci < 2; ci++ {
			c := p.Counters[ci]
			if c.Shield != nil {
				out = append(out, TargetRef{
					Kind:       TargetShield,
					PlayerID:   p.ID,
					ResourceID: c.Shield.ID,
				})
			}
			for _, w := range c.Wines {
				out = append(out, TargetRef{
					Kind:       TargetWine,
					PlayerID:   p.ID,
					ResourceID: w.ID,
				})
			}
		}
	}
	return out
}

// enumerateSwapCounters returns all legal opponent CounterRefs for Hook (single_9).
func enumerateSwapCounters(s *GameState, actorID PlayerID) []CounterRef {
	var out []CounterRef
	for _, p := range s.Players {
		if p.ID == actorID || p.Life != LifeAlive {
			continue
		}
		out = append(out,
			CounterRef{PlayerID: p.ID, Index: 0},
			CounterRef{PlayerID: p.ID, Index: 1},
		)
	}
	return out
}

// orderDamageAllocations stably partitions allocations so direct normal-shield targets resolve first (A09).
func orderDamageAllocations(items []DamageAllocation, cfg RuleConfig) []DamageAllocation {
	if !cfg.ResolveDirectShieldTargetsFirst || len(items) <= 1 {
		out := make([]DamageAllocation, len(items))
		copy(out, items)
		return out
	}
	shields := make([]DamageAllocation, 0, len(items))
	others := make([]DamageAllocation, 0, len(items))
	for _, it := range items {
		if it.Target.Kind == TargetShield {
			shields = append(shields, it)
		} else {
			others = append(others, it)
		}
	}
	return append(shields, others...)
}

func stepDamageBatchFrame(tx *applyTx, frame *ResolutionFrame) (bool, error) {
	db := frame.DamageBatch
	if db.NextTargetIndex >= len(db.Items) {
		return true, nil
	}
	item := db.Items[db.NextTargetIndex]
	// Advance cursor BEFORE pushing child frame so returning from Rescue/Damage never replays this target (Section 6.2).
	db.NextTargetIndex++

	child := ResolutionFrame{
		ID:   tx.state.nextInternalID("fr"),
		Kind: FrameDamage,
		Step: 0,
		Damage: &DamageFrame{
			SourceActorID: db.SourceActorID,
			EffectID:      db.EffectID,
			Target:        item.Target,
			Amount:        item.Amount,
			IgnoreShield:  db.IgnoreShield,
		},
	}
	tx.state.Stack = append(tx.state.Stack, child)
	return false, nil
}

func stepDamageFrame(tx *applyTx, frame *ResolutionFrame) (bool, error) {
	df := frame.Damage
	pIdx := tx.state.playerIndexByID(df.Target.PlayerID)
	if pIdx < 0 || tx.state.Players[pIdx].Life != LifeAlive {
		tx.emit(EventTargetSkipped, df.SourceActorID, TargetSkippedPayload{
			EffectID: df.EffectID,
			Target:   df.Target,
			Reason:   "target_not_alive",
		})
		return true, nil
	}

	p := &tx.state.Players[pIdx]
	switch df.Target.Kind {
	case TargetShield:
		foundIdx := -1
		for ci := 0; ci < 2; ci++ {
			if p.Counters[ci].Shield != nil && p.Counters[ci].Shield.ID == df.Target.ResourceID {
				foundIdx = ci
				break
			}
		}
		if foundIdx < 0 {
			// T35: resource already gone -> skip, do NOT redirect to body.
			tx.emit(EventTargetSkipped, df.SourceActorID, TargetSkippedPayload{
				EffectID: df.EffectID,
				Target:   df.Target,
				Reason:   "resource_not_found",
			})
			return true, nil
		}
		p.Counters[foundIdx].Shield = nil
		tx.emit(EventShieldDestroyed, df.SourceActorID, ShieldDestroyedPayload{
			Counter:    CounterRef{PlayerID: p.ID, Index: foundIdx},
			ResourceID: df.Target.ResourceID,
			ByPlayerID: df.SourceActorID,
			EffectID:   df.EffectID,
		})
		tx.emit(EventDamageResolved, df.SourceActorID, DamageResolvedPayload{
			SourceActorID:     df.SourceActorID,
			EffectID:          df.EffectID,
			Target:            df.Target,
			RequestedDamage:   df.Amount,
			IgnoreShield:      df.IgnoreShield,
			ResourceDestroyed: true,
		})
		return true, nil

	case TargetWine:
		foundCI := -1
		foundWI := -1
		for ci := 0; ci < 2; ci++ {
			for wi, w := range p.Counters[ci].Wines {
				if w.ID == df.Target.ResourceID {
					foundCI = ci
					foundWI = wi
					break
				}
			}
			if foundCI >= 0 {
				break
			}
		}
		if foundCI < 0 {
			tx.emit(EventTargetSkipped, df.SourceActorID, TargetSkippedPayload{
				EffectID: df.EffectID,
				Target:   df.Target,
				Reason:   "resource_not_found",
			})
			return true, nil
		}
		wines := p.Counters[foundCI].Wines
		p.Counters[foundCI].Wines = append(wines[:foundWI], wines[foundWI+1:]...)
		tx.emit(EventWineDestroyed, df.SourceActorID, WineDestroyedPayload{
			Counter:    CounterRef{PlayerID: p.ID, Index: foundCI},
			ResourceID: df.Target.ResourceID,
			ByPlayerID: df.SourceActorID,
			EffectID:   df.EffectID,
		})
		tx.emit(EventDamageResolved, df.SourceActorID, DamageResolvedPayload{
			SourceActorID:     df.SourceActorID,
			EffectID:          df.EffectID,
			Target:            df.Target,
			RequestedDamage:   df.Amount,
			IgnoreShield:      df.IgnoreShield,
			ResourceDestroyed: true,
		})
		return true, nil

	case TargetPlayer:
		rem := runBeforeDamageSkills(tx, df.SourceActorID, p.ID, df.Amount, df.IgnoreShield)
		normalAbsorbed := 0
		extraAbsorbed := 0

		if !df.IgnoreShield {
			// A10: normal shields absorb first in configured counter order ([0, 1]).
			for _, ci := range tx.state.RuleConfig.ShieldConsumeOrder {
				if rem <= 0 {
					break
				}
				if ci >= 0 && ci < 2 && p.Counters[ci].Shield != nil {
					shID := p.Counters[ci].Shield.ID
					p.Counters[ci].Shield = nil
					normalAbsorbed++
					rem--
					tx.emit(EventShieldConsumed, p.ID, ShieldConsumedPayload{
						Counter:    CounterRef{PlayerID: p.ID, Index: ci},
						ResourceID: shID,
						Reason:     df.EffectID,
					})
				}
			}
			// Extra shields absorb second.
			if rem > 0 && p.ExtraShields > 0 {
				if p.ExtraShields >= rem {
					extraAbsorbed = rem
				} else {
					extraAbsorbed = p.ExtraShields
				}
				rem -= extraAbsorbed
				addExtraShield(tx, pIdx, -extraAbsorbed, df.EffectID)
			}
		}

		hpDmg := rem
		if hpDmg > 0 {
			beforeHP := p.HP
			p.HP -= hpDmg
			tx.emit(EventHPChanged, df.SourceActorID, HPChangedPayload{
				PlayerID: p.ID,
				Before:   beforeHP,
				After:    p.HP,
				Delta:    -hpDmg,
				Reason:   df.EffectID,
			})
		}

		tx.emit(EventDamageResolved, df.SourceActorID, DamageResolvedPayload{
			SourceActorID:        df.SourceActorID,
			EffectID:             df.EffectID,
			Target:               df.Target,
			RequestedDamage:      df.Amount,
			NormalShieldAbsorbed: normalAbsorbed,
			ExtraShieldAbsorbed:  extraAbsorbed,
			HPDamage:             hpDmg,
			IgnoreShield:         df.IgnoreShield,
		})

		// Immediately trigger dying & rescue if HP <= 0 (Section 3.5, 3.6).
		if p.HP <= 0 && p.Life == LifeAlive {
			p.Life = LifeDying
			tx.emit(EventPlayerDying, p.ID, PlayerDyingPayload{
				PlayerID: p.ID,
				HP:       p.HP,
			})
			seatOrder := buildRescueSeatOrder(&tx.state)
			rescueFrame := ResolutionFrame{
				ID:   tx.state.nextInternalID("fr"),
				Kind: FrameRescue,
				Step: 0,
				Rescue: &RescueFrame{
					DyingPlayerID: p.ID,
					SeatOrder:     seatOrder,
					CurrentIndex:  0,
				},
			}
			tx.state.Stack = append(tx.state.Stack, rescueFrame)
		}
		return true, nil

	default:
		return true, newGameError(ErrInvalidTarget, "unknown target kind %q", df.Target.Kind)
	}
}

// executeCounterSwap performs the simultaneous Hook (single_9) counter swap (Section 3.4, A06, A15).
func executeCounterSwap(tx *applyTx, actorID PlayerID, src CounterRef, dst CounterRef) error {
	srcPIdx := tx.state.playerIndexByID(src.PlayerID)
	dstPIdx := tx.state.playerIndexByID(dst.PlayerID)
	if srcPIdx < 0 || dstPIdx < 0 {
		return newGameError(ErrInvalidCounter, "swap player not found")
	}
	srcBefore := tx.state.Players[srcPIdx].Counters[src.Index].Value
	dstBefore := tx.state.Players[dstPIdx].Counters[dst.Index].Value

	tx.state.Players[srcPIdx].Counters[src.Index].Value = dstBefore
	tx.state.Players[dstPIdx].Counters[dst.Index].Value = srcBefore

	tx.emit(EventCountersSwapped, actorID, CountersSwappedPayload{
		Source:       src,
		Target:       dst,
		SourceBefore: srcBefore,
		TargetBefore: dstBefore,
		SourceAfter:  dstBefore,
		TargetAfter:  srcBefore,
	})

	// Clear bound resources on any counter whose value actually changed (A15).
	expireResourcesOnValueChange(tx, srcPIdx, src.Index, srcBefore, dstBefore, "hook_swap")
	expireResourcesOnValueChange(tx, dstPIdx, dst.Index, dstBefore, srcBefore, "hook_swap")

	// A06: any side receiving 5 via Hook swap gains a normal shield (no other digit/combo triggers).
	if tx.state.RuleConfig.HookGrantShieldOnFive {
		if dstBefore == 5 {
			grantNormalShield(tx, srcPIdx, src.Index, "single_9_swap")
		}
		if srcBefore == 5 {
			grantNormalShield(tx, dstPIdx, dst.Index, "single_9_swap")
		}
	}
	return nil
}
