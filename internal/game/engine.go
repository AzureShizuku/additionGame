package game

// PlayerConfig specifies a participant when creating a new match.
type PlayerConfig struct {
	ID          PlayerID `json:"id"`
	Name        string   `json:"name"`
	CharacterID string   `json:"characterId,omitempty"`
}

// MatchConfig configures a new match. RuleConfig defaults to DefaultRuleConfig() if zero-valued.
type MatchConfig struct {
	MatchID       string         `json:"matchId"`
	Players       []PlayerConfig `json:"players"`
	RuleConfig    *RuleConfig    `json:"ruleConfig,omitempty"`
	KeepSeatOrder bool           `json:"keepSeatOrder,omitempty"` // For deterministic fixtures; normal matches shuffle via seed.
}

// Update is the authoritative result of a successful Engine.Apply call (Section 5.4).
type Update struct {
	MatchID      string         `json:"matchId"`
	Version      uint64         `json:"version"`
	FromEventSeq uint64         `json:"fromEventSeq"`
	ToEventSeq   uint64         `json:"toEventSeq"`
	Events       []Event        `json:"events"`
	View         GameView       `json:"view"`
	Pending      *PendingAction `json:"pending,omitempty"`
	LegalActions LegalActions   `json:"legalActions"`
}

// Engine is the pure-Go, deterministic, synchronous rules arbiter (Section 2.2, 5.4).
type Engine struct {
	state      GameState
	reg        *Registry
	initEvents []Event
}

type applyTx struct {
	state   GameState
	version uint64
	events  []Event
	reg     *Registry
}

func (tx *applyTx) emit(evType EventType, actorID PlayerID, payload any) {
	tx.state.LastEventSeq++
	tx.events = append(tx.events, Event{
		Seq:     tx.state.LastEventSeq,
		Version: tx.version,
		Type:    evType,
		ActorID: actorID,
		Payload: payload,
	})
}

// NewMatch initializes a new match with deterministic seat ordering (from seed) and enters the first ACTION phase.
func NewMatch(cfg MatchConfig, seed uint64) (*Engine, error) {
	rc := DefaultRuleConfig()
	if cfg.RuleConfig != nil {
		rc = *cfg.RuleConfig
	}
	if cfg.MatchID == "" {
		return nil, newGameError(ErrInvalidCommand, "matchId is required")
	}
	if len(cfg.Players) < rc.MinPlayers || len(cfg.Players) > rc.MaxPlayers {
		return nil, newGameError(ErrInvalidCommand, "player count %d must be between %d and %d", len(cfg.Players), rc.MinPlayers, rc.MaxPlayers)
	}

	rng := newRNGState(seed)
	order := make([]PlayerConfig, len(cfg.Players))
	copy(order, cfg.Players)

	// Deterministic Fisher-Yates shuffle using SplitMix64 unless KeepSeatOrder is explicitly set.
	if !cfg.KeepSeatOrder {
		for i := len(order) - 1; i > 0; i-- {
			j := rng.Intn(i + 1)
			order[i], order[j] = order[j], order[i]
		}
	}

	players := make([]Player, len(order))
	seatOrder := make([]PlayerID, len(order))
	for i, pc := range order {
		if pc.ID == "" {
			return nil, newGameError(ErrInvalidCommand, "player at index %d has empty ID", i)
		}
		charID := pc.CharacterID
		if charID == "" {
			charID = "default"
		}
		name := pc.Name
		if name == "" {
			name = string(pc.ID)
		}
		players[i] = Player{
			ID:          pc.ID,
			Name:        name,
			CharacterID: charID,
			HP:          rc.DefaultMaxHP,
			MaxHP:       rc.DefaultMaxHP,
			Life:        LifeAlive,
			Counters: [2]Counter{
				{Value: rc.InitialCounters[0]},
				{Value: rc.InitialCounters[1]},
			},
			ExtraShields:  0,
			ActionOrdinal: 0,
		}
		seatOrder[i] = pc.ID
	}

	reg := DefaultRegistry(rc)
	tx := &applyTx{
		state: GameState{
			MatchID:      cfg.MatchID,
			RuleVersion:  RuleVersion,
			RuleConfig:   rc,
			Status:       MatchRunning,
			Players:      players,
			TurnIndex:    0,
			TurnNumber:   1,
			RoundNumber:  1,
			Phase:        PhasePrepare,
			TouchBudget:  rc.DefaultTouchBudget,
			TouchUsed:    0,
			Version:      0,
			LastEventSeq: 0,
			NextID:       0,
			RNG:          rng,
		},
		version: 0,
		reg:     reg,
	}

	tx.emit(EventMatchStarted, "", MatchStartedPayload{
		MatchID:     cfg.MatchID,
		RuleVersion: RuleVersion,
		SeatOrder:   seatOrder,
	})
	tx.emit(EventRoundStarted, "", RoundStartedPayload{RoundNumber: 1})
	tx.emit(EventTurnStarted, players[0].ID, TurnStartedPayload{
		PlayerID:    players[0].ID,
		SeatIndex:   0,
		TurnNumber:  1,
		RoundNumber: 1,
	})
	tx.emit(EventPhaseChanged, players[0].ID, PhaseChangedPayload{
		PlayerID: players[0].ID,
		To:       PhasePrepare,
	})

	if err := runResolutionLoop(tx); err != nil {
		return nil, err
	}
	if err := tx.state.ValidateInvariants(); err != nil {
		return nil, err
	}

	return &Engine{
		state:      tx.state,
		reg:        reg,
		initEvents: tx.events,
	}, nil
}

// RestoreMatch restores an Engine from a previously captured GameState snapshot after validating invariants.
func RestoreMatch(snapshot GameState, registry *Registry) (*Engine, error) {
	cloned := snapshot.Clone()
	if err := cloned.ValidateInvariants(); err != nil {
		return nil, err
	}
	reg := registry
	if reg == nil {
		reg = DefaultRegistry(cloned.RuleConfig)
	}
	return &Engine{
		state: cloned,
		reg:   reg,
	}, nil
}

// InitEvents returns a copy of the version-0 initialization events from NewMatch.
func (e *Engine) InitEvents() []Event {
	out := make([]Event, len(e.initEvents))
	copy(out, e.initEvents)
	return out
}

// Snapshot returns a deep copy of the authoritative GameState.
func (e *Engine) Snapshot() GameState {
	return e.state.Clone()
}

// Apply transactionally validates and executes a command on a candidate state copy.
// On any error, the engine's authoritative state, version, event sequence, resource IDs, and RNG remain untouched.
func (e *Engine) Apply(actor PlayerID, cmd Command) (Update, error) {
	// 1. Validate command envelope against current state.
	if e.state.Status != MatchRunning {
		return Update{}, newGameError(ErrMatchFinished, "match %s is already finished", e.state.MatchID)
	}
	if cmd.MatchID != e.state.MatchID {
		return Update{}, newGameError(ErrMatchMismatch, "command matchId %q does not match %q", cmd.MatchID, e.state.MatchID)
	}
	if cmd.ExpectedVersion != e.state.Version {
		return Update{}, newGameError(ErrStaleVersion, "expected version %d, current version is %d", cmd.ExpectedVersion, e.state.Version)
	}
	if actor == "" || e.state.playerIndexByID(actor) < 0 {
		return Update{}, newGameError(ErrNotYourTurn, "unknown actor %q", actor)
	}

	// 2. Create candidate transaction copy.
	tx := &applyTx{
		state:   e.state.Clone(),
		version: e.state.Version + 1,
		reg:     e.reg,
	}
	fromSeq := e.state.LastEventSeq + 1

	// 3. Dispatch command.
	if tx.state.Pending != nil {
		switch cmd.Kind {
		case CmdSelectTargets:
			if err := resolveSelectTargets(tx, actor, cmd.SelectTargets); err != nil {
				return Update{}, err
			}
		case CmdAllocateDamage:
			if err := resolveAllocateDamage(tx, actor, cmd.AllocateDamage); err != nil {
				return Update{}, err
			}
		case CmdSelectCounter:
			if err := resolveSelectCounter(tx, actor, cmd.SelectCounter); err != nil {
				return Update{}, err
			}
		case CmdRescueWine:
			if err := resolveRescueWine(tx, actor, cmd.RescueWine); err != nil {
				return Update{}, err
			}
		case CmdPassRescue:
			if err := resolvePassRescue(tx, actor, cmd.PassRescue); err != nil {
				return Update{}, err
			}
		default:
			return Update{}, newGameError(ErrPendingActionRequired, "pending action %s (%s) must be resolved first", tx.state.Pending.RequestID, tx.state.Pending.Kind)
		}
	} else {
		switch cmd.Kind {
		case CmdTouch:
			if cmd.Touch == nil {
				return Update{}, newGameError(ErrInvalidCommand, "TOUCH payload is required")
			}
			if err := executeTouch(tx, actor, cmd.Touch.Source, cmd.Touch.Target); err != nil {
				return Update{}, err
			}
		case CmdUseWine:
			if cmd.UseWine == nil {
				return Update{}, newGameError(ErrInvalidCommand, "USE_WINE payload is required")
			}
			if err := useWineActive(tx, actor, cmd.UseWine.WineID); err != nil {
				return Update{}, err
			}
		case CmdEndAction:
			if err := executeEndAction(tx, actor); err != nil {
				return Update{}, err
			}
		case CmdSelectTargets, CmdAllocateDamage, CmdSelectCounter, CmdRescueWine, CmdPassRescue:
			return Update{}, newGameError(ErrRequestExpired, "no active pending action for %s", cmd.Kind)
		default:
			return Update{}, newGameError(ErrInvalidCommand, "command %q is not valid in current state", cmd.Kind)
		}
	}

	// 4. Advance resolution stack & automatic phases until next input point or finish.
	if err := runResolutionLoop(tx); err != nil {
		return Update{}, err
	}

	// 5. Validate all invariants before commit.
	tx.state.Version = tx.version
	if err := tx.state.ValidateInvariants(); err != nil {
		return Update{}, err
	}

	// 6. Atomic commit.
	e.state = tx.state

	view := e.ViewFor(actor)
	return Update{
		MatchID:      e.state.MatchID,
		Version:      e.state.Version,
		FromEventSeq: fromSeq,
		ToEventSeq:   e.state.LastEventSeq,
		Events:       tx.events,
		View:         view,
		Pending:      view.Pending,
		LegalActions: view.LegalActions,
	}, nil
}

func runResolutionLoop(tx *applyTx) error {
	steps := 0
	for tx.state.Status == MatchRunning && tx.state.Pending == nil {
		if len(tx.state.Stack) == 0 {
			if !advanceAutomaticPhase(tx) {
				break
			}
			steps++
			if steps > MaxResolutionStepsPerApply {
				return newGameError(ErrInternalResolutionLimit, "exceeded %d automatic resolution steps", MaxResolutionStepsPerApply)
			}
			continue
		}

		steps++
		if steps > MaxResolutionStepsPerApply {
			return newGameError(ErrInternalResolutionLimit, "exceeded %d resolution stack steps", MaxResolutionStepsPerApply)
		}

		topIdx := len(tx.state.Stack) - 1
		frame := &tx.state.Stack[topIdx]
		var (
			done bool
			err  error
		)
		switch frame.Kind {
		case FrameEffect:
			done, err = stepEffectFrame(tx, frame)
		case FrameDamageBatch:
			done, err = stepDamageBatchFrame(tx, frame)
		case FrameDamage:
			done, err = stepDamageFrame(tx, frame)
		case FrameRescue:
			done, err = stepRescueFrame(tx, frame)
		case FrameDeath:
			done, err = stepDeathFrame(tx, frame)
		default:
			return newGameError(ErrInvalidCommand, "unhandled resolution frame kind %q", frame.Kind)
		}
		if err != nil {
			return err
		}
		if tx.state.Status == MatchFinished {
			break
		}
		if done {
			// Pop the completed frame (preserving any child frames pushed above topIdx).
			tx.state.Stack = append(tx.state.Stack[:topIdx], tx.state.Stack[topIdx+1:]...)
		}
	}
	return nil
}
