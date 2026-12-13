package game

// FrameKind identifies the concrete payload type of a ResolutionFrame (Section 6.2).
type FrameKind string

const (
	FramePhase       FrameKind = "PHASE"
	FrameTouch       FrameKind = "TOUCH"
	FrameEffect      FrameKind = "EFFECT"
	FrameDamageBatch FrameKind = "DAMAGE_BATCH"
	FrameDamage      FrameKind = "DAMAGE"
	FrameRescue      FrameKind = "RESCUE"
	FrameDeath       FrameKind = "DEATH"
	FrameSkill       FrameKind = "SKILL"
)

// ResolutionFrame is an explicit, serializable unit of execution on the engine's resolution stack.
// Exactly one typed payload pointer corresponding to Kind is non-nil.
type ResolutionFrame struct {
	ID   string    `json:"id"`
	Kind FrameKind `json:"kind"`
	Step int       `json:"step"`

	Phase       *PhaseFrame       `json:"phase,omitempty"`
	Touch       *TouchFrame       `json:"touch,omitempty"`
	Effect      *EffectFrame      `json:"effect,omitempty"`
	DamageBatch *DamageBatchFrame `json:"damageBatch,omitempty"`
	Damage      *DamageFrame      `json:"damage,omitempty"`
	Rescue      *RescueFrame      `json:"rescue,omitempty"`
	Death       *DeathFrame       `json:"death,omitempty"`
	Skill       *SkillFrame       `json:"skill,omitempty"`
}

func (f ResolutionFrame) Clone() ResolutionFrame {
	out := f
	if f.Phase != nil {
		v := *f.Phase
		out.Phase = &v
	}
	if f.Touch != nil {
		v := *f.Touch
		out.Touch = &v
	}
	if f.Effect != nil {
		v := *f.Effect
		if len(f.Effect.SelectedTargets) > 0 {
			v.SelectedTargets = append([]TargetRef(nil), f.Effect.SelectedTargets...)
		}
		if len(f.Effect.Allocations) > 0 {
			v.Allocations = append([]DamageAllocation(nil), f.Effect.Allocations...)
		}
		if f.Effect.SwapTarget != nil {
			st := *f.Effect.SwapTarget
			v.SwapTarget = &st
		}
		out.Effect = &v
	}
	if f.DamageBatch != nil {
		v := *f.DamageBatch
		if len(f.DamageBatch.Items) > 0 {
			v.Items = append([]DamageAllocation(nil), f.DamageBatch.Items...)
		}
		out.DamageBatch = &v
	}
	if f.Damage != nil {
		v := *f.Damage
		out.Damage = &v
	}
	if f.Rescue != nil {
		v := *f.Rescue
		if len(f.Rescue.SeatOrder) > 0 {
			v.SeatOrder = append([]PlayerID(nil), f.Rescue.SeatOrder...)
		}
		out.Rescue = &v
	}
	if f.Death != nil {
		v := *f.Death
		out.Death = &v
	}
	if f.Skill != nil {
		v := *f.Skill
		out.Skill = &v
	}
	return out
}

type PhaseFrame struct {
	TargetPhase Phase `json:"targetPhase"`
}

type TouchFrame struct {
	ActorID PlayerID   `json:"actorId"`
	Source  CounterRef `json:"source"`
	Target  CounterRef `json:"target"`
}

type EffectFrame struct {
	EffectID        string             `json:"effectId"`
	ActorID         PlayerID           `json:"actorId"`
	Source          CounterRef         `json:"source"`
	IsCombo         bool               `json:"isCombo"`
	SelectedTargets []TargetRef        `json:"selectedTargets,omitempty"`
	Allocations     []DamageAllocation `json:"allocations,omitempty"`
	SwapTarget      *CounterRef        `json:"swapTarget,omitempty"`
}

type DamageBatchFrame struct {
	SourceActorID   PlayerID           `json:"sourceActorId"`
	EffectID        string             `json:"effectId"`
	IgnoreShield    bool               `json:"ignoreShield"`
	Items           []DamageAllocation `json:"items,omitempty"`
	NextTargetIndex int                `json:"nextTargetIndex"`
}

type DamageFrame struct {
	SourceActorID PlayerID  `json:"sourceActorId"`
	EffectID      string    `json:"effectId"`
	Target        TargetRef `json:"target"`
	Amount        int       `json:"amount"`
	IgnoreShield  bool      `json:"ignoreShield"`
}

type RescueFrame struct {
	DyingPlayerID   PlayerID   `json:"dyingPlayerId"`
	SeatOrder       []PlayerID `json:"seatOrder"`
	CurrentIndex    int        `json:"currentIndex"`
	CurrentDeclined bool       `json:"currentDeclined"`
}

type DeathFrame struct {
	PlayerID PlayerID `json:"playerId"`
}

type SkillFrame struct {
	SkillID string   `json:"skillId"`
	ActorID PlayerID `json:"actorId"`
}
