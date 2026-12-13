package game

// validateTouch checks all preconditions for a normal TOUCH command (Section 3.1, 5.3, 6.3).
func validateTouch(s *GameState, actorID PlayerID, src CounterRef, dst CounterRef) (srcPIdx int, dstPIdx int, err error) {
	if s.Status != MatchRunning {
		return -1, -1, newGameError(ErrMatchFinished, "match is already finished")
	}
	if s.Pending != nil {
		return -1, -1, newGameError(ErrPendingActionRequired, "pending action %s must be resolved first", s.Pending.RequestID)
	}
	if s.Phase != PhaseAction {
		return -1, -1, newGameError(ErrWrongPhase, "TOUCH is only allowed in ACTION phase")
	}
	cur := s.Players[s.TurnIndex]
	if cur.ID != actorID {
		return -1, -1, newGameError(ErrNotYourTurn, "actor %s is not current turn player %s", actorID, cur.ID)
	}
	if cur.Life != LifeAlive {
		return -1, -1, newGameError(ErrInvalidCommand, "current player %s is not alive", actorID)
	}
	if s.TouchUsed >= s.TouchBudget {
		return -1, -1, newGameError(ErrTouchLimitReached, "touch budget exhausted (%d/%d)", s.TouchUsed, s.TouchBudget)
	}

	if src.Index < 0 || src.Index > 1 {
		return -1, -1, newGameError(ErrInvalidCounter, "source counter index %d out of [0,1]", src.Index)
	}
	if dst.Index < 0 || dst.Index > 1 {
		return -1, -1, newGameError(ErrInvalidCounter, "target counter index %d out of [0,1]", dst.Index)
	}
	if src.PlayerID != actorID {
		return -1, -1, newGameError(ErrInvalidCounter, "source counter must belong to actor %s, got %s", actorID, src.PlayerID)
	}
	if dst.PlayerID == actorID {
		return -1, -1, newGameError(ErrInvalidCounter, "target counter must belong to another player")
	}

	srcPIdx = s.playerIndexByID(src.PlayerID)
	dstPIdx = s.playerIndexByID(dst.PlayerID)
	if srcPIdx < 0 || dstPIdx < 0 {
		return -1, -1, newGameError(ErrInvalidCounter, "unknown player in counter ref")
	}
	if s.Players[dstPIdx].Life != LifeAlive {
		return -1, -1, newGameError(ErrInvalidCounter, "target player %s is not alive", dst.PlayerID)
	}

	return srcPIdx, dstPIdx, nil
}

// executeTouch performs steps 1-5 of Section 6.3 and pushes explicit EffectFrame(s) onto the stack.
func executeTouch(tx *applyTx, actorID PlayerID, src CounterRef, dst CounterRef) error {
	srcPIdx, dstPIdx, err := validateTouch(&tx.state, actorID, src, dst)
	if err != nil {
		return err
	}

	before := tx.state.Players[srcPIdx].Counters[src.Index].Value
	targetVal := tx.state.Players[dstPIdx].Counters[dst.Index].Value
	after := (before + targetVal) % 10

	tx.state.TouchUsed++
	tx.emit(EventTouchPerformed, actorID, TouchPerformedPayload{
		Source:      src,
		Target:      dst,
		Before:      before,
		TargetValue: targetVal,
		After:       after,
	})

	if after != before {
		tx.state.Players[srcPIdx].Counters[src.Index].Value = after
		tx.emit(EventCounterChanged, actorID, CounterChangedPayload{
			Counter: src,
			Before:  before,
			After:   after,
			Reason:  "touch",
		})
		expireResourcesOnValueChange(tx, srcPIdx, src.Index, before, after, "value_changed")
	}

	counters := [2]int{
		tx.state.Players[srcPIdx].Counters[0].Value,
		tx.state.Players[srcPIdx].Counters[1].Value,
	}
	triggered := tx.reg.ResolveTriggeredEffects(counters, after, tx.state.RuleConfig)

	// Push EffectFrames in reverse order so the first triggered effect executes on top of the stack (LIFO).
	for i := len(triggered) - 1; i >= 0; i-- {
		spec := triggered[i]
		frame := ResolutionFrame{
			ID:   tx.state.nextInternalID("fr"),
			Kind: FrameEffect,
			Step: 0,
			Effect: &EffectFrame{
				EffectID: spec.ID,
				ActorID:  actorID,
				Source:   src,
				IsCombo:  spec.IsCombo,
			},
		}
		tx.state.Stack = append(tx.state.Stack, frame)
	}
	return nil
}

// stepEffectFrame executes one step of an EffectFrame on the resolution stack.
// In M1, immediate non-targeting resource effects (SHIELD, WINE, FORTRESS) execute completely;
// targeting/damage/swap/bull/split effects emit EffectTriggered and complete cleanly so M1
// turn flow and trigger-matrix tests work without unimplemented M2 PendingActions.
func stepEffectFrame(tx *applyTx, frame *ResolutionFrame) (done bool, err error) {
	ef := frame.Effect
	spec, ok := tx.reg.LookupByID(ef.EffectID)
	if !ok {
		return true, newGameError(ErrInvalidCommand, "unknown effect %q", ef.EffectID)
	}

	pIdx := tx.state.playerIndexByID(ef.ActorID)
	if pIdx < 0 {
		return true, newGameError(ErrInvalidCommand, "effect actor %q not found", ef.ActorID)
	}
	counters := [2]int{
		tx.state.Players[pIdx].Counters[0].Value,
		tx.state.Players[pIdx].Counters[1].Value,
	}

	if frame.Step == 0 {
		tx.emit(EventEffectTriggered, ef.ActorID, EffectTriggeredPayload{
			EffectID:   spec.ID,
			EffectName: spec.Name,
			EffectKind: spec.Kind,
			Source:     ef.Source,
			Counters:   counters,
			IsCombo:    spec.IsCombo,
		})
		frame.Step = 1
	}

	switch spec.Kind {
	case EffectShield:
		grantNormalShield(tx, pIdx, ef.Source.Index, spec.ID)
		return true, nil

	case EffectWine:
		grantWine(tx, pIdx, ef.Source.Index)
		return true, nil

	case EffectFortress:
		// A04: repair both 5 counters to 1 normal shield each, then +1 extra shield.
		if tx.state.RuleConfig.FortressRepairBothCounters {
			grantNormalShield(tx, pIdx, 0, spec.ID)
			grantNormalShield(tx, pIdx, 1, spec.ID)
		}
		addExtraShield(tx, pIdx, tx.state.RuleConfig.FortressExtraShieldGain, spec.ID)
		return true, nil

	case EffectDamage:
		if frame.Step == 1 {
			valid := enumerateValidTargets(&tx.state, ef.ActorID, spec.AllowSelfTarget)
			if len(valid) == 0 {
				tx.emit(EventEffectSkipped, ef.ActorID, EffectSkippedPayload{
					EffectID: spec.ID,
					Reason:   "no_valid_targets",
				})
				return true, nil
			}
			maxT := spec.MaxTargets
			if maxT <= 0 {
				maxT = 1
			}
			if maxT > len(valid) {
				maxT = len(valid)
			}
			minT := 1
			if tx.state.RuleConfig.RequireMaxMultiTargetsWhenAvailable {
				minT = maxT
			}
			reqID := tx.state.nextInternalID("req")
			tx.state.Pending = &PendingAction{
				RequestID:  reqID,
				FrameID:    frame.ID,
				Kind:       PendingAttackTargets,
				ActorID:    ef.ActorID,
				PromptCode: spec.ID,
				Options: ChoiceOptions{
					EffectID:     spec.ID,
					MinTargets:   minT,
					MaxTargets:   maxT,
					TotalDamage:  spec.Damage,
					ValidTargets: valid,
				},
			}
			tx.emit(EventChoiceRequested, ef.ActorID, ChoiceRequestedPayload{
				RequestID:  reqID,
				Kind:       PendingAttackTargets,
				ActorID:    ef.ActorID,
				PromptCode: spec.ID,
			})
			frame.Step = 2
			return false, nil
		}
		// Step == 2: player selected targets -> push DamageBatchFrame.
		items := make([]DamageAllocation, len(ef.SelectedTargets))
		for i, t := range ef.SelectedTargets {
			items[i] = DamageAllocation{Target: t, Amount: spec.Damage}
		}
		ordered := orderDamageAllocations(items, tx.state.RuleConfig)
		batchFrame := ResolutionFrame{
			ID:   tx.state.nextInternalID("fr"),
			Kind: FrameDamageBatch,
			Step: 0,
			DamageBatch: &DamageBatchFrame{
				SourceActorID:   ef.ActorID,
				EffectID:        spec.ID,
				IgnoreShield:    spec.IgnoreShield,
				Items:           ordered,
				NextTargetIndex: 0,
			},
		}
		tx.state.Stack = append(tx.state.Stack, batchFrame)
		return true, nil

	case EffectBull:
		// A05: Heal self immediately by BullHealAmount (2), capped at MaxHP, no wine added, BEFORE attacking.
		if frame.Step == 1 {
			p := &tx.state.Players[pIdx]
			if p.Life == LifeAlive && p.HP < p.MaxHP && tx.state.RuleConfig.BullHealAmount > 0 {
				beforeHP := p.HP
				p.HP += tx.state.RuleConfig.BullHealAmount
				if p.HP > p.MaxHP {
					p.HP = p.MaxHP
				}
				tx.emit(EventHPChanged, ef.ActorID, HPChangedPayload{
					PlayerID: p.ID,
					Before:   beforeHP,
					After:    p.HP,
					Delta:    p.HP - beforeHP,
					Reason:   spec.ID,
				})
			}
			frame.Step = 2
		}
		if frame.Step == 2 {
			valid := enumerateValidTargets(&tx.state, ef.ActorID, spec.AllowSelfTarget)
			if len(valid) == 0 {
				tx.emit(EventEffectSkipped, ef.ActorID, EffectSkippedPayload{
					EffectID: spec.ID,
					Reason:   "no_valid_targets",
				})
				return true, nil
			}
			reqID := tx.state.nextInternalID("req")
			tx.state.Pending = &PendingAction{
				RequestID:  reqID,
				FrameID:    frame.ID,
				Kind:       PendingAttackTargets,
				ActorID:    ef.ActorID,
				PromptCode: spec.ID,
				Options: ChoiceOptions{
					EffectID:     spec.ID,
					MinTargets:   1,
					MaxTargets:   1,
					TotalDamage:  spec.Damage,
					ValidTargets: valid,
				},
			}
			tx.emit(EventChoiceRequested, ef.ActorID, ChoiceRequestedPayload{
				RequestID:  reqID,
				Kind:       PendingAttackTargets,
				ActorID:    ef.ActorID,
				PromptCode: spec.ID,
			})
			frame.Step = 3
			return false, nil
		}
		// Step == 3: push DamageBatchFrame for Bull attack.
		items := make([]DamageAllocation, len(ef.SelectedTargets))
		for i, t := range ef.SelectedTargets {
			items[i] = DamageAllocation{Target: t, Amount: spec.Damage}
		}
		ordered := orderDamageAllocations(items, tx.state.RuleConfig)
		batchFrame := ResolutionFrame{
			ID:   tx.state.nextInternalID("fr"),
			Kind: FrameDamageBatch,
			Step: 0,
			DamageBatch: &DamageBatchFrame{
				SourceActorID:   ef.ActorID,
				EffectID:        spec.ID,
				IgnoreShield:    spec.IgnoreShield,
				Items:           ordered,
				NextTargetIndex: 0,
			},
		}
		tx.state.Stack = append(tx.state.Stack, batchFrame)
		return true, nil

	case EffectSplit:
		if frame.Step == 1 {
			valid := enumerateValidTargets(&tx.state, ef.ActorID, spec.AllowSelfTarget)
			if len(valid) == 0 {
				tx.emit(EventEffectSkipped, ef.ActorID, EffectSkippedPayload{
					EffectID: spec.ID,
					Reason:   "no_valid_targets",
				})
				return true, nil
			}
			maxT := spec.MaxTargets
			if maxT > len(valid) {
				maxT = len(valid)
			}
			reqID := tx.state.nextInternalID("req")
			tx.state.Pending = &PendingAction{
				RequestID:  reqID,
				FrameID:    frame.ID,
				Kind:       PendingSplitDamage,
				ActorID:    ef.ActorID,
				PromptCode: spec.ID,
				Options: ChoiceOptions{
					EffectID:     spec.ID,
					MinTargets:   1,
					MaxTargets:   maxT,
					TotalDamage:  spec.Damage,
					ValidTargets: valid,
				},
			}
			tx.emit(EventChoiceRequested, ef.ActorID, ChoiceRequestedPayload{
				RequestID:  reqID,
				Kind:       PendingSplitDamage,
				ActorID:    ef.ActorID,
				PromptCode: spec.ID,
			})
			frame.Step = 2
			return false, nil
		}
		// Step == 2: push DamageBatchFrame with ordered split allocations.
		ordered := orderDamageAllocations(ef.Allocations, tx.state.RuleConfig)
		batchFrame := ResolutionFrame{
			ID:   tx.state.nextInternalID("fr"),
			Kind: FrameDamageBatch,
			Step: 0,
			DamageBatch: &DamageBatchFrame{
				SourceActorID:   ef.ActorID,
				EffectID:        spec.ID,
				IgnoreShield:    spec.IgnoreShield,
				Items:           ordered,
				NextTargetIndex: 0,
			},
		}
		tx.state.Stack = append(tx.state.Stack, batchFrame)
		return true, nil

	case EffectSwap:
		if frame.Step == 1 {
			validCounters := enumerateSwapCounters(&tx.state, ef.ActorID)
			if len(validCounters) == 0 {
				tx.emit(EventEffectSkipped, ef.ActorID, EffectSkippedPayload{
					EffectID: spec.ID,
					Reason:   "no_valid_counters",
				})
				return true, nil
			}
			reqID := tx.state.nextInternalID("req")
			tx.state.Pending = &PendingAction{
				RequestID:  reqID,
				FrameID:    frame.ID,
				Kind:       PendingSwapCounter,
				ActorID:    ef.ActorID,
				PromptCode: spec.ID,
				Options: ChoiceOptions{
					EffectID:      spec.ID,
					ValidCounters: validCounters,
				},
			}
			tx.emit(EventChoiceRequested, ef.ActorID, ChoiceRequestedPayload{
				RequestID:  reqID,
				Kind:       PendingSwapCounter,
				ActorID:    ef.ActorID,
				PromptCode: spec.ID,
			})
			frame.Step = 2
			return false, nil
		}
		// Step == 2: execute simultaneous counter swap.
		if ef.SwapTarget == nil {
			return true, newGameError(ErrInvalidCounter, "swap target not set")
		}
		if err := executeCounterSwap(tx, ef.ActorID, ef.Source, *ef.SwapTarget); err != nil {
			return true, err
		}
		return true, nil

	default:
		return true, newGameError(ErrInvalidCommand, "unsupported effect kind %q", spec.Kind)
	}
}
