package game

// enterActionPhase transitions the current seat from PREPARE into ACTION,
// incrementing ActionOrdinal and resetting the turn's touch budget (Section 6.1).
func enterActionPhase(tx *applyTx) {
	p := &tx.state.Players[tx.state.TurnIndex]
	prev := tx.state.Phase
	tx.state.Phase = PhaseAction
	p.ActionOrdinal++
	tx.state.TouchBudget = tx.state.RuleConfig.DefaultTouchBudget
	tx.state.TouchUsed = 0
	tx.emit(EventPhaseChanged, p.ID, PhaseChangedPayload{
		PlayerID: p.ID,
		From:     prev,
		To:       PhaseAction,
	})
	runActionStartSkills(tx)
}

// executeEndAction validates and triggers the transition from ACTION to END (A13).
func executeEndAction(tx *applyTx, actorID PlayerID) error {
	if tx.state.Phase != PhaseAction {
		return newGameError(ErrWrongPhase, "END_ACTION is only allowed in ACTION phase")
	}
	cur := tx.state.Players[tx.state.TurnIndex]
	if cur.ID != actorID {
		return newGameError(ErrNotYourTurn, "actor %s is not current turn player %s", actorID, cur.ID)
	}
	if tx.state.TouchUsed < tx.state.TouchBudget {
		return newGameError(ErrTouchRequired, "must complete mandatory touch before ending action (%d/%d)", tx.state.TouchUsed, tx.state.TouchBudget)
	}
	tx.state.Phase = PhaseEnd
	tx.emit(EventPhaseChanged, cur.ID, PhaseChangedPayload{
		PlayerID: cur.ID,
		From:     PhaseAction,
		To:       PhaseEnd,
	})
	return nil
}

// advanceAutomaticPhase performs automatic phase transitions when the resolution stack is empty
// and no PendingAction is active (PREPARE -> ACTION, END -> next alive player's PREPARE -> ACTION).
// Returns true if a transition was performed.
func advanceAutomaticPhase(tx *applyTx) bool {
	if tx.state.Status != MatchRunning || tx.state.Pending != nil || len(tx.state.Stack) > 0 {
		return false
	}

	switch tx.state.Phase {
	case PhasePrepare:
		enterActionPhase(tx)
		return true

	case PhaseAction:
		// A12 / T45: If the current turn player died during their own ACTION phase and all
		// remaining resolution frames have completed, automatically advance to END -> next alive seat.
		if tx.state.Players[tx.state.TurnIndex].Life == LifeDead {
			cur := tx.state.Players[tx.state.TurnIndex]
			tx.state.Phase = PhaseEnd
			tx.emit(EventPhaseChanged, cur.ID, PhaseChangedPayload{
				PlayerID: cur.ID,
				From:     PhaseAction,
				To:       PhaseEnd,
			})
			return true
		}
		return false

	case PhaseEnd:
		cur := tx.state.Players[tx.state.TurnIndex]
		tx.emit(EventTurnEnded, cur.ID, TurnEndedPayload{
			PlayerID:   cur.ID,
			TurnNumber: tx.state.TurnNumber,
		})

		nextIdx, wrapped := findNextAliveSeat(&tx.state, tx.state.TurnIndex)
		if nextIdx < 0 {
			// No alive players left; finish as draw.
			tx.state.Status = MatchFinished
			tx.state.Result = &MatchResult{IsDraw: true, Reason: "no_alive_players"}
			tx.emit(EventMatchFinished, "", *tx.state.Result)
			return false
		}

		if wrapped {
			tx.state.RoundNumber++
			tx.emit(EventRoundStarted, "", RoundStartedPayload{
				RoundNumber: tx.state.RoundNumber,
			})
		}

		tx.state.TurnIndex = nextIdx
		tx.state.TurnNumber++
		tx.state.Phase = PhasePrepare
		nextPlayer := tx.state.Players[nextIdx]
		tx.emit(EventTurnStarted, nextPlayer.ID, TurnStartedPayload{
			PlayerID:    nextPlayer.ID,
			SeatIndex:   nextIdx,
			TurnNumber:  tx.state.TurnNumber,
			RoundNumber: tx.state.RoundNumber,
		})
		tx.emit(EventPhaseChanged, nextPlayer.ID, PhaseChangedPayload{
			PlayerID: nextPlayer.ID,
			From:     PhaseEnd,
			To:       PhasePrepare,
		})
		return true

	default:
		return false
	}
}

// findNextAliveSeat locates the next ALIVE seat strictly after startIdx in circular seat order.
// wrapped is true if the search crossed the end of the Players slice.
func findNextAliveSeat(s *GameState, startIdx int) (nextIdx int, wrapped bool) {
	n := len(s.Players)
	if n == 0 {
		return -1, false
	}
	for step := 1; step <= n; step++ {
		idx := (startIdx + step) % n
		if startIdx+step >= n {
			wrapped = true
		}
		if s.Players[idx].Life == LifeAlive {
			return idx, wrapped
		}
	}
	return -1, false
}
