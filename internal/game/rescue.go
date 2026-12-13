package game

// buildRescueSeatOrder returns all non-DEAD player IDs starting from the current turn seat (Section 3.6, T32).
func buildRescueSeatOrder(s *GameState) []PlayerID {
	n := len(s.Players)
	out := make([]PlayerID, 0, n)
	for offset := 0; offset < n; offset++ {
		idx := (s.TurnIndex + offset) % n
		if s.Players[idx].Life != LifeDead {
			out = append(out, s.Players[idx].ID)
		}
	}
	return out
}

func collectRescueWines(p *Player) []ResourceID {
	var out []ResourceID
	for ci := 0; ci < 2; ci++ {
		for _, w := range p.Counters[ci].Wines {
			// Rescue ignores AvailableFromAction restriction (Section 3.4).
			out = append(out, w.ID)
		}
	}
	return out
}

func stepRescueFrame(tx *applyTx, frame *ResolutionFrame) (bool, error) {
	rf := frame.Rescue
	dyingIdx := tx.state.playerIndexByID(rf.DyingPlayerID)
	if dyingIdx < 0 {
		return true, newGameError(ErrInvalidCommand, "dying player %q not found", rf.DyingPlayerID)
	}
	dying := &tx.state.Players[dyingIdx]

	if frame.Step == 0 {
		tx.emit(EventRescueStarted, rf.DyingPlayerID, RescueStartedPayload{
			DyingPlayerID: rf.DyingPlayerID,
			SeatOrder:     append([]PlayerID(nil), rf.SeatOrder...),
		})
		frame.Step = 1
	}

	// If already recovered to HP > 0, end rescue immediately.
	if dying.HP > 0 {
		dying.Life = LifeAlive
		tx.emit(EventPlayerRecovered, dying.ID, PlayerRecoveredPayload{
			PlayerID: dying.ID,
			HP:       dying.HP,
		})
		tx.emit(EventRescueEnded, dying.ID, RescueEndedPayload{
			DyingPlayerID: dying.ID,
			Recovered:     true,
		})
		return true, nil
	}

	if rf.CurrentDeclined {
		rf.CurrentDeclined = false
		rf.CurrentIndex++
	}

	for rf.CurrentIndex < len(rf.SeatOrder) {
		askerID := rf.SeatOrder[rf.CurrentIndex]
		askerIdx := tx.state.playerIndexByID(askerID)
		if askerIdx < 0 || tx.state.Players[askerIdx].Life == LifeDead {
			rf.CurrentIndex++
			continue
		}
		wines := collectRescueWines(&tx.state.Players[askerIdx])
		if len(wines) == 0 {
			// Automatically skip players with no rescue resources (Section 3.6, 6.4).
			rf.CurrentIndex++
			continue
		}

		reqID := tx.state.nextInternalID("req")
		tx.state.Pending = &PendingAction{
			RequestID:  reqID,
			FrameID:    frame.ID,
			Kind:       PendingRescue,
			ActorID:    askerID,
			PromptCode: "RESCUE",
			Options: ChoiceOptions{
				DyingPlayerID:  dying.ID,
				NeededHeal:     1 - dying.HP,
				AvailableWines: wines,
			},
		}
		tx.emit(EventChoiceRequested, askerID, ChoiceRequestedPayload{
			RequestID:  reqID,
			Kind:       PendingRescue,
			ActorID:    askerID,
			PromptCode: "RESCUE",
		})
		return false, nil
	}

	// Full circle completed and HP is still <= 0 -> player dies.
	tx.emit(EventRescueEnded, dying.ID, RescueEndedPayload{
		DyingPlayerID: dying.ID,
		Recovered:     false,
	})
	deathFrame := ResolutionFrame{
		ID:   tx.state.nextInternalID("fr"),
		Kind: FrameDeath,
		Step: 0,
		Death: &DeathFrame{
			PlayerID: dying.ID,
		},
	}
	tx.state.Stack = append(tx.state.Stack, deathFrame)
	return true, nil
}

func stepDeathFrame(tx *applyTx, frame *ResolutionFrame) (bool, error) {
	pIdx := tx.state.playerIndexByID(frame.Death.PlayerID)
	if pIdx < 0 {
		return true, newGameError(ErrInvalidCommand, "death player %q not found", frame.Death.PlayerID)
	}
	p := &tx.state.Players[pIdx]
	p.Life = LifeDead

	// Clear all bound resources and extra shields immediately (A12).
	for ci := 0; ci < 2; ci++ {
		ref := CounterRef{PlayerID: p.ID, Index: ci}
		if p.Counters[ci].Shield != nil {
			shID := p.Counters[ci].Shield.ID
			p.Counters[ci].Shield = nil
			tx.emit(EventShieldExpired, p.ID, ShieldExpiredPayload{
				Counter:    ref,
				ResourceID: shID,
				Reason:     "player_died",
			})
		}
		if len(p.Counters[ci].Wines) > 0 {
			wines := p.Counters[ci].Wines
			p.Counters[ci].Wines = nil
			for _, w := range wines {
				tx.emit(EventWineExpired, p.ID, WineExpiredPayload{
					Counter:    ref,
					ResourceID: w.ID,
					Reason:     "player_died",
				})
			}
		}
	}
	if p.ExtraShields > 0 {
		addExtraShield(tx, pIdx, -p.ExtraShields, "player_died")
	}

	tx.emit(EventPlayerDied, p.ID, PlayerDiedPayload{
		PlayerID: p.ID,
	})

	// A12: Free-for-all immediate win/draw check when <= 1 survivor remains.
	if tx.state.RuleConfig.ImmediateWinCheckOnDeath {
		survivorCount := 0
		var lastSurvivor PlayerID
		for _, pl := range tx.state.Players {
			if pl.Life != LifeDead {
				survivorCount++
				lastSurvivor = pl.ID
			}
		}
		if survivorCount <= 1 {
			tx.state.Status = MatchFinished
			tx.state.Stack = nil
			tx.state.Pending = nil
			if survivorCount == 1 {
				tx.state.Result = &MatchResult{
					WinnerID: lastSurvivor,
					IsDraw:   false,
					Reason:   "last_survivor",
				}
			} else {
				tx.state.Result = &MatchResult{
					IsDraw: true,
					Reason: "no_survivors",
				}
			}
			tx.emit(EventMatchFinished, "", *tx.state.Result)
			return false, nil
		}
	}

	return true, nil
}

// resolveRescueWine handles a RESCUE_WINE command for the active PendingRescue.
func resolveRescueWine(tx *applyTx, actorID PlayerID, payload *RescueWinePayload) error {
	if payload == nil || payload.RequestID == "" || payload.WineID == "" {
		return newGameError(ErrInvalidCommand, "RESCUE_WINE requires requestId and wineId")
	}
	pending := tx.state.Pending
	if pending.Kind != PendingRescue {
		return newGameError(ErrPendingActionRequired, "pending action is %s, not RESCUE", pending.Kind)
	}
	if payload.RequestID != pending.RequestID {
		return newGameError(ErrRequestExpired, "requestId %q does not match active %q", payload.RequestID, pending.RequestID)
	}
	if actorID != pending.ActorID {
		return newGameError(ErrNotYourTurn, "actor %s is not the awaited rescuer %s", actorID, pending.ActorID)
	}

	actorIdx := tx.state.playerIndexByID(actorID)
	dyingIdx := tx.state.playerIndexByID(pending.Options.DyingPlayerID)
	if actorIdx < 0 || dyingIdx < 0 {
		return newGameError(ErrInvalidCommand, "rescue player not found")
	}

	asker := &tx.state.Players[actorIdx]
	foundCI := -1
	foundWI := -1
	for ci := 0; ci < 2; ci++ {
		for wi, w := range asker.Counters[ci].Wines {
			if w.ID == payload.WineID {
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
		return newGameError(ErrResourceNotFound, "wine %s not found on actor %s", payload.WineID, actorID)
	}

	wines := asker.Counters[foundCI].Wines
	asker.Counters[foundCI].Wines = append(wines[:foundWI], wines[foundWI+1:]...)

	dying := &tx.state.Players[dyingIdx]
	tx.emit(EventWineUsed, actorID, WineUsedPayload{
		Counter:    CounterRef{PlayerID: actorID, Index: foundCI},
		ResourceID: payload.WineID,
		TargetID:   dying.ID,
		Mode:       "RESCUE",
	})
	beforeHP := dying.HP
	dying.HP++
	if dying.HP > dying.MaxHP {
		dying.HP = dying.MaxHP
	}
	tx.emit(EventHPChanged, actorID, HPChangedPayload{
		PlayerID: dying.ID,
		Before:   beforeHP,
		After:    dying.HP,
		Delta:    dying.HP - beforeHP,
		Reason:   "rescue_wine",
	})
	tx.emit(EventChoiceResolved, actorID, ChoiceResolvedPayload{
		RequestID: pending.RequestID,
		Kind:      pending.Kind,
		ActorID:   actorID,
	})

	tx.state.Pending = nil
	// If A11 forbids consecutive rescue by the same player, mark declined so next step advances seat.
	if !tx.state.RuleConfig.AllowConsecutiveRescueBySamePlayer {
		top := &tx.state.Stack[len(tx.state.Stack)-1]
		if top.Rescue != nil {
			top.Rescue.CurrentDeclined = true
		}
	}
	return nil
}

// resolvePassRescue handles a PASS_RESCUE command for the active PendingRescue.
func resolvePassRescue(tx *applyTx, actorID PlayerID, payload *PassRescuePayload) error {
	if payload == nil || payload.RequestID == "" {
		return newGameError(ErrInvalidCommand, "PASS_RESCUE requires requestId")
	}
	pending := tx.state.Pending
	if pending.Kind != PendingRescue {
		return newGameError(ErrPendingActionRequired, "pending action is %s, not RESCUE", pending.Kind)
	}
	if payload.RequestID != pending.RequestID {
		return newGameError(ErrRequestExpired, "requestId %q does not match active %q", payload.RequestID, pending.RequestID)
	}
	if actorID != pending.ActorID {
		return newGameError(ErrNotYourTurn, "actor %s is not the awaited rescuer %s", actorID, pending.ActorID)
	}

	tx.emit(EventRescuePassed, actorID, RescuePassedPayload{
		ActorID:       actorID,
		DyingPlayerID: pending.Options.DyingPlayerID,
	})
	tx.emit(EventChoiceResolved, actorID, ChoiceResolvedPayload{
		RequestID: pending.RequestID,
		Kind:      pending.Kind,
		ActorID:   actorID,
	})

	tx.state.Pending = nil
	top := &tx.state.Stack[len(tx.state.Stack)-1]
	if top.Rescue != nil {
		top.Rescue.CurrentDeclined = true
	}
	return nil
}
