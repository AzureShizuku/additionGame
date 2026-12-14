package game

import "math"

// grantNormalShield grants a normal shield to a counter whose value is 5 (A03).
// If a shield already exists on that counter, it is a no-op (no stacking, ID unchanged).
func grantNormalShield(tx *applyTx, pIdx int, cIdx int, reason string) {
	p := &tx.state.Players[pIdx]
	c := &p.Counters[cIdx]
	if c.Value != 5 {
		return
	}
	if c.Shield != nil {
		// A03: max 1 normal shield per counter; do not stack or replace ID.
		return
	}
	id := tx.state.nextResourceID("sh")
	c.Shield = &Shield{ID: id}
	tx.emit(EventShieldGranted, p.ID, ShieldGrantedPayload{
		Counter:    CounterRef{PlayerID: p.ID, Index: cIdx},
		ResourceID: id,
		Reason:     reason,
	})
}

// grantWine grants a new wine bottle bound to a counter whose value is 6 (A02).
// Multiple bottles can stack on the same 6 counter with distinct IDs.
// The wine becomes actively usable starting from the owner's next own ACTION phase (A07).
func grantWine(tx *applyTx, pIdx int, cIdx int) {
	p := &tx.state.Players[pIdx]
	c := &p.Counters[cIdx]
	if c.Value != 6 {
		return
	}
	if !tx.state.RuleConfig.StackWinePerCounter && len(c.Wines) > 0 {
		return
	}
	id := tx.state.nextResourceID("wn")
	availFrom := p.ActionOrdinal
	if tx.state.RuleConfig.WineActiveFromNextOwnAction {
		availFrom = p.ActionOrdinal + 1
	}
	c.Wines = append(c.Wines, Wine{
		ID:                  id,
		AvailableFromAction: availFrom,
	})
	tx.emit(EventWineGranted, p.ID, WineGrantedPayload{
		Counter:             CounterRef{PlayerID: p.ID, Index: cIdx},
		ResourceID:          id,
		AvailableFromAction: availFrom,
	})
}

// expireResourcesOnValueChange removes bound resources when a counter leaves 5 or 6.
// If oldVal == newVal, resources are preserved (Section 3.1, A15).
func expireResourcesOnValueChange(tx *applyTx, pIdx int, cIdx int, oldVal int, newVal int, reason string) {
	if oldVal == newVal {
		return
	}
	p := &tx.state.Players[pIdx]
	c := &p.Counters[cIdx]
	ref := CounterRef{PlayerID: p.ID, Index: cIdx}

	if oldVal == 5 && c.Shield != nil {
		id := c.Shield.ID
		c.Shield = nil
		tx.emit(EventShieldExpired, p.ID, ShieldExpiredPayload{
			Counter:    ref,
			ResourceID: id,
			Reason:     reason,
		})
	}
	if oldVal == 6 && len(c.Wines) > 0 {
		expired := c.Wines
		c.Wines = nil
		for _, w := range expired {
			tx.emit(EventWineExpired, p.ID, WineExpiredPayload{
				Counter:    ref,
				ResourceID: w.ID,
				Reason:     reason,
			})
		}
	}
}

// addExtraShield safely adjusts a player's extra shields without integer overflow or negative wrap.
func addExtraShield(tx *applyTx, pIdx int, delta int, reason string) {
	if delta == 0 {
		return
	}
	p := &tx.state.Players[pIdx]
	before := p.ExtraShields
	var after int
	if delta > 0 {
		if before > math.MaxInt-delta {
			after = math.MaxInt
		} else {
			after = before + delta
		}
	} else {
		after = before + delta
		if after < 0 {
			after = 0
		}
	}
	p.ExtraShields = after
	tx.emit(EventExtraShieldChanged, p.ID, ExtraShieldChangedPayload{
		PlayerID: p.ID,
		Before:   before,
		After:    after,
		Delta:    after - before,
		Reason:   reason,
	})
}

// useWineActive executes an active USE_WINE command during the owner's ACTION phase (Section 3.4, A07).
// Active wine use heals the owner by 1 (up to MaxHP) and does not consume touch budget.
func useWineActive(tx *applyTx, actorID PlayerID, wineID ResourceID) error {
	if wineID == "" {
		return newGameError(ErrInvalidCommand, "wineId is required")
	}
	if tx.state.Phase != PhaseAction {
		return newGameError(ErrWrongPhase, "USE_WINE is only allowed in ACTION phase")
	}
	cur := &tx.state.Players[tx.state.TurnIndex]
	if cur.ID != actorID {
		return newGameError(ErrNotYourTurn, "actor %s is not the current turn player %s", actorID, cur.ID)
	}
	if cur.Life != LifeAlive {
		return newGameError(ErrInvalidCommand, "actor %s is not alive", actorID)
	}

	foundCounter := -1
	foundWineIdx := -1
	var wine Wine
	for ci := 0; ci < 2; ci++ {
		for wi, w := range cur.Counters[ci].Wines {
			if w.ID == wineID {
				foundCounter = ci
				foundWineIdx = wi
				wine = w
				break
			}
		}
		if foundCounter >= 0 {
			break
		}
	}
	if foundCounter < 0 {
		return newGameError(ErrResourceNotFound, "wine %s not found on actor %s", wineID, actorID)
	}

	if tx.state.RuleConfig.WineActiveFromNextOwnAction && cur.ActionOrdinal < wine.AvailableFromAction {
		return newGameError(ErrWineNotAvailable, "wine %s is not actively usable until action ordinal %d (current %d)", wineID, wine.AvailableFromAction, cur.ActionOrdinal)
	}
	if cur.HP >= cur.MaxHP {
		return newGameError(ErrWineNotAvailable, "actor %s is already at max HP (%d/%d)", actorID, cur.HP, cur.MaxHP)
	}

	// Remove the wine bottle.
	wines := cur.Counters[foundCounter].Wines
	cur.Counters[foundCounter].Wines = append(wines[:foundWineIdx], wines[foundWineIdx+1:]...)

	tx.emit(EventWineUsed, actorID, WineUsedPayload{
		Counter:    CounterRef{PlayerID: actorID, Index: foundCounter},
		ResourceID: wineID,
		TargetID:   actorID,
		Mode:       "ACTIVE",
	})

	beforeHP := cur.HP
	cur.HP++
	if cur.HP > cur.MaxHP {
		cur.HP = cur.MaxHP
	}
	tx.emit(EventHPChanged, actorID, HPChangedPayload{
		PlayerID: actorID,
		Before:   beforeHP,
		After:    cur.HP,
		Delta:    cur.HP - beforeHP,
		Reason:   "use_wine",
	})
	return nil
}
