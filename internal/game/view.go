package game

// GameView is the read-only public snapshot projected for a specific viewer (Section 7.2).
type GameView struct {
	MatchID         string         `json:"matchId"`
	RuleVersion     string         `json:"ruleVersion"`
	Version         uint64         `json:"version"`
	LastEventSeq    uint64         `json:"lastEventSeq"`
	Status          MatchStatus    `json:"status"`
	RoundNumber     uint64         `json:"roundNumber"`
	TurnNumber      uint64         `json:"turnNumber"`
	CurrentPlayerID PlayerID       `json:"currentPlayerId"`
	Phase           Phase          `json:"phase"`
	TouchBudget     int            `json:"touchBudget"`
	TouchUsed       int            `json:"touchUsed"`
	Players         []PlayerView   `json:"players"`
	Pending         *PendingAction `json:"pending,omitempty"`
	LegalActions    LegalActions   `json:"legalActions"`
	Result          *MatchResult   `json:"result,omitempty"`
}

type PlayerView struct {
	ID            PlayerID       `json:"id"`
	Name          string         `json:"name"`
	CharacterID   string         `json:"characterId"`
	HP            int            `json:"hp"`
	MaxHP         int            `json:"maxHp"`
	Life          LifeStatus     `json:"life"`
	Counters      [2]CounterView `json:"counters"`
	ExtraShields  int            `json:"extraShields"`
	ActionOrdinal uint64         `json:"actionOrdinal"`
}

type CounterView struct {
	Index  int         `json:"index"`
	Value  int         `json:"value"`
	Shield *ShieldView `json:"shield,omitempty"`
	Wines  []WineView  `json:"wines,omitempty"`
}

type ShieldView struct {
	ID ResourceID `json:"id"`
}

type WineView struct {
	ID                  ResourceID `json:"id"`
	AvailableFromAction uint64     `json:"availableFromAction"`
	UsableNow           bool       `json:"usableNow"`
}

type TouchOption struct {
	Source CounterRef `json:"source"`
	Target CounterRef `json:"target"`
}

type LegalActions struct {
	CanTouch      bool          `json:"canTouch"`
	TouchOptions  []TouchOption `json:"touchOptions,omitempty"`
	UsableWines   []ResourceID  `json:"usableWines,omitempty"`
	CanEndAction  bool          `json:"canEndAction"`
	PendingAction bool          `json:"pendingAction"`
}

type TriggeredEffectSummary struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Kind    EffectKind `json:"kind"`
	IsCombo bool       `json:"isCombo"`
}

// TouchPreview is a strictly read-only preview of a candidate touch (Section 5.4).
type TouchPreview struct {
	Source      CounterRef               `json:"source"`
	Target      CounterRef               `json:"target"`
	Before      int                      `json:"before"`
	TargetValue int                      `json:"targetValue"`
	After       int                      `json:"after"`
	Changed     bool                     `json:"changed"`
	Effects     []TriggeredEffectSummary `json:"effects,omitempty"`
}

// ViewFor returns an immutable public snapshot projected for viewer.
func (e *Engine) ViewFor(viewer PlayerID) GameView {
	s := &e.state
	players := make([]PlayerView, len(s.Players))
	for i, p := range s.Players {
		pv := PlayerView{
			ID:            p.ID,
			Name:          p.Name,
			CharacterID:   p.CharacterID,
			HP:            p.HP,
			MaxHP:         p.MaxHP,
			Life:          p.Life,
			ExtraShields:  p.ExtraShields,
			ActionOrdinal: p.ActionOrdinal,
		}
		for ci := 0; ci < 2; ci++ {
			c := p.Counters[ci]
			cv := CounterView{
				Index: ci,
				Value: c.Value,
			}
			if c.Shield != nil {
				cv.Shield = &ShieldView{ID: c.Shield.ID}
			}
			if len(c.Wines) > 0 {
				cv.Wines = make([]WineView, len(c.Wines))
				for wi, w := range c.Wines {
					usable := s.Status == MatchRunning &&
						s.Pending == nil &&
						s.Phase == PhaseAction &&
						s.Players[s.TurnIndex].ID == p.ID &&
						p.Life == LifeAlive &&
						p.HP < p.MaxHP &&
						(!s.RuleConfig.WineActiveFromNextOwnAction || p.ActionOrdinal >= w.AvailableFromAction)
					cv.Wines[wi] = WineView{
						ID:                  w.ID,
						AvailableFromAction: w.AvailableFromAction,
						UsableNow:           usable,
					}
				}
			}
			pv.Counters[ci] = cv
		}
		players[i] = pv
	}

	var pending *PendingAction
	if s.Pending != nil {
		cp := s.Pending.Clone()
		// Non-responders see who is awaited without receiving actionable options (Section 7.2).
		if viewer != "" && cp.ActorID != viewer {
			cp.Options = ChoiceOptions{
				EffectID:      cp.Options.EffectID,
				DyingPlayerID: cp.Options.DyingPlayerID,
				NeededHeal:    cp.Options.NeededHeal,
			}
		}
		pending = &cp
	}

	var result *MatchResult
	if s.Result != nil {
		r := *s.Result
		result = &r
	}

	return GameView{
		MatchID:         s.MatchID,
		RuleVersion:     s.RuleVersion,
		Version:         s.Version,
		LastEventSeq:    s.LastEventSeq,
		Status:          s.Status,
		RoundNumber:     s.RoundNumber,
		TurnNumber:      s.TurnNumber,
		CurrentPlayerID: s.Players[s.TurnIndex].ID,
		Phase:           s.Phase,
		TouchBudget:     s.TouchBudget,
		TouchUsed:       s.TouchUsed,
		Players:         players,
		Pending:         pending,
		LegalActions:    e.LegalActions(viewer),
		Result:          result,
	}
}

// LegalActions enumerates all currently legal actions for actor without mutating engine state.
func (e *Engine) LegalActions(actor PlayerID) LegalActions {
	s := &e.state
	var la LegalActions
	if s.Status != MatchRunning || actor == "" {
		return la
	}
	if s.Pending != nil {
		if s.Pending.ActorID == actor {
			la.PendingAction = true
		}
		return la
	}
	cur := s.Players[s.TurnIndex]
	if cur.ID != actor || cur.Life != LifeAlive || s.Phase != PhaseAction {
		return la
	}

	if s.TouchUsed < s.TouchBudget {
		for srcIdx := 0; srcIdx < 2; srcIdx++ {
			for _, other := range s.Players {
				if other.ID == actor || other.Life != LifeAlive {
					continue
				}
				for dstIdx := 0; dstIdx < 2; dstIdx++ {
					la.TouchOptions = append(la.TouchOptions, TouchOption{
						Source: CounterRef{PlayerID: actor, Index: srcIdx},
						Target: CounterRef{PlayerID: other.ID, Index: dstIdx},
					})
				}
			}
		}
		la.CanTouch = len(la.TouchOptions) > 0
	}

	if cur.HP < cur.MaxHP {
		for ci := 0; ci < 2; ci++ {
			for _, w := range cur.Counters[ci].Wines {
				if !s.RuleConfig.WineActiveFromNextOwnAction || cur.ActionOrdinal >= w.AvailableFromAction {
					la.UsableWines = append(la.UsableWines, w.ID)
				}
			}
		}
	}

	la.CanEndAction = s.TouchUsed >= s.TouchBudget
	return la
}

// PreviewTouch computes the read-only outcome of a touch without consuming RNG, resources, or budget.
func (e *Engine) PreviewTouch(actor PlayerID, src CounterRef, dst CounterRef) (TouchPreview, error) {
	srcPIdx, dstPIdx, err := validateTouch(&e.state, actor, src, dst)
	if err != nil {
		return TouchPreview{}, err
	}
	before := e.state.Players[srcPIdx].Counters[src.Index].Value
	targetVal := e.state.Players[dstPIdx].Counters[dst.Index].Value
	after := (before + targetVal) % 10

	counters := [2]int{
		e.state.Players[srcPIdx].Counters[0].Value,
		e.state.Players[srcPIdx].Counters[1].Value,
	}
	counters[src.Index] = after

	specs := e.reg.ResolveTriggeredEffects(counters, after, e.state.RuleConfig)
	summaries := make([]TriggeredEffectSummary, len(specs))
	for i, sp := range specs {
		summaries[i] = TriggeredEffectSummary{
			ID:      sp.ID,
			Name:    sp.Name,
			Kind:    sp.Kind,
			IsCombo: sp.IsCombo,
		}
	}

	return TouchPreview{
		Source:      src,
		Target:      dst,
		Before:      before,
		TargetValue: targetVal,
		After:       after,
		Changed:     after != before,
		Effects:     summaries,
	}, nil
}
