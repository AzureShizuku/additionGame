package game

// PendingKind enumerates mandatory interactive input requests paused on the resolution stack.
type PendingKind string

const (
	PendingAttackTargets PendingKind = "ATTACK_TARGETS"
	PendingSplitDamage   PendingKind = "SPLIT_DAMAGE"
	PendingSwapCounter   PendingKind = "SWAP_COUNTER"
	PendingRescue        PendingKind = "RESCUE"
	PendingSkillChoice   PendingKind = "SKILL_CHOICE"
)

// ChoiceOptions carries server-authoritative valid options for a PendingAction.
type ChoiceOptions struct {
	EffectID       string       `json:"effectId,omitempty"`
	MinTargets     int          `json:"minTargets,omitempty"`
	MaxTargets     int          `json:"maxTargets,omitempty"`
	TotalDamage    int          `json:"totalDamage,omitempty"`
	ValidTargets   []TargetRef  `json:"validTargets,omitempty"`
	ValidCounters  []CounterRef `json:"validCounters,omitempty"`
	DyingPlayerID  PlayerID     `json:"dyingPlayerId,omitempty"`
	NeededHeal     int          `json:"neededHeal,omitempty"`
	AvailableWines []ResourceID `json:"availableWines,omitempty"`
}

func (o ChoiceOptions) Clone() ChoiceOptions {
	out := o
	if len(o.ValidTargets) > 0 {
		out.ValidTargets = append([]TargetRef(nil), o.ValidTargets...)
	}
	if len(o.ValidCounters) > 0 {
		out.ValidCounters = append([]CounterRef(nil), o.ValidCounters...)
	}
	if len(o.AvailableWines) > 0 {
		out.AvailableWines = append([]ResourceID(nil), o.AvailableWines...)
	}
	return out
}

// PendingAction represents an active mandatory choice awaiting a specific ActorID.
type PendingAction struct {
	RequestID  string        `json:"requestId"`
	FrameID    string        `json:"frameId"`
	Kind       PendingKind   `json:"kind"`
	ActorID    PlayerID      `json:"actorId"`
	Options    ChoiceOptions `json:"options"`
	PromptCode string        `json:"promptCode"`
}

func (p PendingAction) Clone() PendingAction {
	out := p
	out.Options = p.Options.Clone()
	return out
}

func containsTarget(valid []TargetRef, target TargetRef) bool {
	for _, v := range valid {
		if v == target {
			return true
		}
	}
	return false
}

func containsCounter(valid []CounterRef, c CounterRef) bool {
	for _, v := range valid {
		if v == c {
			return true
		}
	}
	return false
}

func resolveSelectTargets(tx *applyTx, actorID PlayerID, payload *SelectTargetsPayload) error {
	if payload == nil || payload.RequestID == "" {
		return newGameError(ErrInvalidCommand, "SELECT_TARGETS requires requestId")
	}
	pending := tx.state.Pending
	if pending.Kind != PendingAttackTargets {
		return newGameError(ErrPendingActionRequired, "pending action is %s, not ATTACK_TARGETS", pending.Kind)
	}
	if payload.RequestID != pending.RequestID {
		return newGameError(ErrRequestExpired, "requestId %q does not match active %q", payload.RequestID, pending.RequestID)
	}
	if actorID != pending.ActorID {
		return newGameError(ErrNotYourTurn, "actor %s is not the awaited actor %s", actorID, pending.ActorID)
	}

	opts := pending.Options
	if len(payload.Targets) < opts.MinTargets || len(payload.Targets) > opts.MaxTargets {
		return newGameError(ErrInvalidTarget, "target count %d outside [%d,%d]", len(payload.Targets), opts.MinTargets, opts.MaxTargets)
	}

	seen := make(map[TargetRef]struct{}, len(payload.Targets))
	for _, t := range payload.Targets {
		if t.Kind == TargetPlayer && t.ResourceID != "" {
			return newGameError(ErrInvalidTarget, "PLAYER target must not specify resourceId")
		}
		if _, dup := seen[t]; dup {
			return newGameError(ErrDuplicateTarget, "duplicate target %+v", t)
		}
		seen[t] = struct{}{}
		if !containsTarget(opts.ValidTargets, t) {
			return newGameError(ErrInvalidTarget, "target %+v is not in valid target set", t)
		}
	}

	top := &tx.state.Stack[len(tx.state.Stack)-1]
	if top.Effect == nil || top.ID != pending.FrameID {
		return newGameError(ErrInvalidCommand, "pending frame mismatch")
	}
	top.Effect.SelectedTargets = append([]TargetRef(nil), payload.Targets...)

	tx.emit(EventChoiceResolved, actorID, ChoiceResolvedPayload{
		RequestID: pending.RequestID,
		Kind:      pending.Kind,
		ActorID:   actorID,
	})
	tx.state.Pending = nil
	return nil
}

func resolveAllocateDamage(tx *applyTx, actorID PlayerID, payload *AllocateDamagePayload) error {
	if payload == nil || payload.RequestID == "" {
		return newGameError(ErrInvalidCommand, "ALLOCATE_DAMAGE requires requestId")
	}
	pending := tx.state.Pending
	if pending.Kind != PendingSplitDamage {
		return newGameError(ErrPendingActionRequired, "pending action is %s, not SPLIT_DAMAGE", pending.Kind)
	}
	if payload.RequestID != pending.RequestID {
		return newGameError(ErrRequestExpired, "requestId %q does not match active %q", payload.RequestID, pending.RequestID)
	}
	if actorID != pending.ActorID {
		return newGameError(ErrNotYourTurn, "actor %s is not the awaited actor %s", actorID, pending.ActorID)
	}

	opts := pending.Options
	if len(payload.Allocations) < 1 || len(payload.Allocations) > opts.MaxTargets {
		return newGameError(ErrInvalidAllocation, "allocation count %d outside [1,%d]", len(payload.Allocations), opts.MaxTargets)
	}

	seen := make(map[TargetRef]struct{}, len(payload.Allocations))
	total := 0
	for _, a := range payload.Allocations {
		if a.Amount <= 0 {
			return newGameError(ErrInvalidAllocation, "allocation amount must be positive, got %d", a.Amount)
		}
		if a.Target.Kind == TargetPlayer && a.Target.ResourceID != "" {
			return newGameError(ErrInvalidTarget, "PLAYER target must not specify resourceId")
		}
		if _, dup := seen[a.Target]; dup {
			return newGameError(ErrDuplicateTarget, "duplicate target %+v in damage allocation", a.Target)
		}
		seen[a.Target] = struct{}{}
		if !containsTarget(opts.ValidTargets, a.Target) {
			return newGameError(ErrInvalidTarget, "target %+v is not in valid target set", a.Target)
		}
		total += a.Amount
	}
	if total != opts.TotalDamage {
		return newGameError(ErrInvalidAllocation, "total allocated damage %d must equal %d", total, opts.TotalDamage)
	}

	top := &tx.state.Stack[len(tx.state.Stack)-1]
	if top.Effect == nil || top.ID != pending.FrameID {
		return newGameError(ErrInvalidCommand, "pending frame mismatch")
	}
	top.Effect.Allocations = append([]DamageAllocation(nil), payload.Allocations...)

	tx.emit(EventChoiceResolved, actorID, ChoiceResolvedPayload{
		RequestID: pending.RequestID,
		Kind:      pending.Kind,
		ActorID:   actorID,
	})
	tx.state.Pending = nil
	return nil
}

func resolveSelectCounter(tx *applyTx, actorID PlayerID, payload *SelectCounterPayload) error {
	if payload == nil || payload.RequestID == "" {
		return newGameError(ErrInvalidCommand, "SELECT_COUNTER requires requestId")
	}
	pending := tx.state.Pending
	if pending.Kind != PendingSwapCounter {
		return newGameError(ErrPendingActionRequired, "pending action is %s, not SWAP_COUNTER", pending.Kind)
	}
	if payload.RequestID != pending.RequestID {
		return newGameError(ErrRequestExpired, "requestId %q does not match active %q", payload.RequestID, pending.RequestID)
	}
	if actorID != pending.ActorID {
		return newGameError(ErrNotYourTurn, "actor %s is not the awaited actor %s", actorID, pending.ActorID)
	}

	if !containsCounter(pending.Options.ValidCounters, payload.Counter) {
		return newGameError(ErrInvalidCounter, "counter %+v is not a valid swap target", payload.Counter)
	}

	top := &tx.state.Stack[len(tx.state.Stack)-1]
	if top.Effect == nil || top.ID != pending.FrameID {
		return newGameError(ErrInvalidCommand, "pending frame mismatch")
	}
	c := payload.Counter
	top.Effect.SwapTarget = &c

	tx.emit(EventChoiceResolved, actorID, ChoiceResolvedPayload{
		RequestID: pending.RequestID,
		Kind:      pending.Kind,
		ActorID:   actorID,
	})
	tx.state.Pending = nil
	return nil
}
