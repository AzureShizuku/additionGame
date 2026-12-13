package game

// EventType enumerates all domain events emitted by the rules engine (Section 5.5).
type EventType string

const (
	// Turn & match lifecycle
	EventMatchStarted  EventType = "MatchStarted"
	EventRoundStarted  EventType = "RoundStarted"
	EventTurnStarted   EventType = "TurnStarted"
	EventPhaseChanged  EventType = "PhaseChanged"
	EventTurnEnded     EventType = "TurnEnded"
	EventMatchFinished EventType = "MatchFinished"

	// Counter & effect triggers
	EventTouchPerformed  EventType = "TouchPerformed"
	EventCounterChanged  EventType = "CounterChanged"
	EventCountersSwapped EventType = "CountersSwapped"
	EventEffectTriggered EventType = "EffectTriggered"

	// Resources
	EventShieldGranted     EventType = "ShieldGranted"
	EventShieldConsumed    EventType = "ShieldConsumed"
	EventShieldDestroyed   EventType = "ShieldDestroyed"
	EventShieldExpired     EventType = "ShieldExpired"
	EventWineGranted       EventType = "WineGranted"
	EventWineUsed          EventType = "WineUsed"
	EventWineDestroyed     EventType = "WineDestroyed"
	EventWineExpired       EventType = "WineExpired"
	EventExtraShieldChanged EventType = "ExtraShieldChanged"

	// Resolution & HP
	EventChoiceRequested EventType = "ChoiceRequested"
	EventChoiceResolved  EventType = "ChoiceResolved"
	EventDamageResolved  EventType = "DamageResolved"
	EventTargetSkipped   EventType = "TargetSkipped"
	EventEffectSkipped   EventType = "EffectSkipped"
	EventHPChanged       EventType = "HPChanged"

	// Dying & rescue
	EventPlayerDying     EventType = "PlayerDying"
	EventRescueStarted   EventType = "RescueStarted"
	EventRescuePassed    EventType = "RescuePassed"
	EventPlayerRecovered EventType = "PlayerRecovered"
	EventPlayerDied      EventType = "PlayerDied"
	EventRescueEnded     EventType = "RescueEnded"

	// Skills (reserved for future characters)
	EventSkillTriggered EventType = "SkillTriggered"
	EventSkillActivated EventType = "SkillActivated"
	EventSkillResolved  EventType = "SkillResolved"
)

// Event is an immutable ordered audit & animation record emitted by Engine.Apply.
type Event struct {
	Seq     uint64    `json:"seq"`
	Version uint64    `json:"version"`
	Type    EventType `json:"type"`
	ActorID PlayerID  `json:"actorId,omitempty"`
	Payload any       `json:"payload,omitempty"`
}

type MatchStartedPayload struct {
	MatchID     string     `json:"matchId"`
	RuleVersion string     `json:"ruleVersion"`
	SeatOrder   []PlayerID `json:"seatOrder"`
}

type RoundStartedPayload struct {
	RoundNumber uint64 `json:"roundNumber"`
}

type TurnStartedPayload struct {
	PlayerID    PlayerID `json:"playerId"`
	SeatIndex   int      `json:"seatIndex"`
	TurnNumber  uint64   `json:"turnNumber"`
	RoundNumber uint64   `json:"roundNumber"`
}

type PhaseChangedPayload struct {
	PlayerID PlayerID `json:"playerId"`
	From     Phase    `json:"from,omitempty"`
	To       Phase    `json:"to"`
}

type TurnEndedPayload struct {
	PlayerID   PlayerID `json:"playerId"`
	TurnNumber uint64   `json:"turnNumber"`
}

type TouchPerformedPayload struct {
	Source      CounterRef `json:"source"`
	Target      CounterRef `json:"target"`
	Before      int        `json:"before"`
	TargetValue int        `json:"targetValue"`
	After       int        `json:"after"`
}

type CounterChangedPayload struct {
	Counter CounterRef `json:"counter"`
	Before  int        `json:"before"`
	After   int        `json:"after"`
	Reason  string     `json:"reason"`
}

type EffectTriggeredPayload struct {
	EffectID    string     `json:"effectId"`
	EffectName  string     `json:"effectName"`
	EffectKind  EffectKind `json:"effectKind"`
	Source      CounterRef `json:"source"`
	Counters    [2]int     `json:"counters"`
	IsCombo     bool       `json:"isCombo"`
}

type ShieldGrantedPayload struct {
	Counter    CounterRef `json:"counter"`
	ResourceID ResourceID `json:"resourceId"`
	Reason     string     `json:"reason"`
}

type ShieldExpiredPayload struct {
	Counter    CounterRef `json:"counter"`
	ResourceID ResourceID `json:"resourceId"`
	Reason     string     `json:"reason"`
}

type WineGrantedPayload struct {
	Counter             CounterRef `json:"counter"`
	ResourceID          ResourceID `json:"resourceId"`
	AvailableFromAction uint64     `json:"availableFromAction"`
}

type WineUsedPayload struct {
	Counter    CounterRef `json:"counter"`
	ResourceID ResourceID `json:"resourceId"`
	TargetID   PlayerID   `json:"targetId"`
	Mode       string     `json:"mode"` // ACTIVE | RESCUE
}

type WineExpiredPayload struct {
	Counter    CounterRef `json:"counter"`
	ResourceID ResourceID `json:"resourceId"`
	Reason     string     `json:"reason"`
}

type ExtraShieldChangedPayload struct {
	PlayerID PlayerID `json:"playerId"`
	Before   int      `json:"before"`
	After    int      `json:"after"`
	Delta    int      `json:"delta"`
	Reason   string   `json:"reason"`
}

type HPChangedPayload struct {
	PlayerID PlayerID `json:"playerId"`
	Before   int      `json:"before"`
	After    int      `json:"after"`
	Delta    int      `json:"delta"`
	Reason   string   `json:"reason"`
}

type CountersSwappedPayload struct {
	Source       CounterRef `json:"source"`
	Target       CounterRef `json:"target"`
	SourceBefore int        `json:"sourceBefore"`
	TargetBefore int        `json:"targetBefore"`
	SourceAfter  int        `json:"sourceAfter"`
	TargetAfter  int        `json:"targetAfter"`
}

type ShieldConsumedPayload struct {
	Counter    CounterRef `json:"counter"`
	ResourceID ResourceID `json:"resourceId"`
	Reason     string     `json:"reason"`
}

type ShieldDestroyedPayload struct {
	Counter    CounterRef `json:"counter"`
	ResourceID ResourceID `json:"resourceId"`
	ByPlayerID PlayerID   `json:"byPlayerId"`
	EffectID   string     `json:"effectId"`
}

type WineDestroyedPayload struct {
	Counter    CounterRef `json:"counter"`
	ResourceID ResourceID `json:"resourceId"`
	ByPlayerID PlayerID   `json:"byPlayerId"`
	EffectID   string     `json:"effectId"`
}

type ChoiceRequestedPayload struct {
	RequestID  string      `json:"requestId"`
	Kind       PendingKind `json:"kind"`
	ActorID    PlayerID    `json:"actorId"`
	PromptCode string      `json:"promptCode"`
}

type ChoiceResolvedPayload struct {
	RequestID string      `json:"requestId"`
	Kind      PendingKind `json:"kind"`
	ActorID   PlayerID    `json:"actorId"`
}

type DamageResolvedPayload struct {
	SourceActorID        PlayerID  `json:"sourceActorId"`
	EffectID             string    `json:"effectId"`
	Target               TargetRef `json:"target"`
	RequestedDamage      int       `json:"requestedDamage"`
	NormalShieldAbsorbed int       `json:"normalShieldAbsorbed"`
	ExtraShieldAbsorbed  int       `json:"extraShieldAbsorbed"`
	HPDamage             int       `json:"hpDamage"`
	IgnoreShield         bool      `json:"ignoreShield"`
	ResourceDestroyed    bool      `json:"resourceDestroyed,omitempty"`
}

type TargetSkippedPayload struct {
	EffectID string    `json:"effectId"`
	Target   TargetRef `json:"target"`
	Reason   string    `json:"reason"`
}

type EffectSkippedPayload struct {
	EffectID string `json:"effectId"`
	Reason   string `json:"reason"`
}

type PlayerDyingPayload struct {
	PlayerID PlayerID `json:"playerId"`
	HP       int      `json:"hp"`
}

type RescueStartedPayload struct {
	DyingPlayerID PlayerID   `json:"dyingPlayerId"`
	SeatOrder     []PlayerID `json:"seatOrder"`
}

type RescuePassedPayload struct {
	ActorID       PlayerID `json:"actorId"`
	DyingPlayerID PlayerID `json:"dyingPlayerId"`
}

type PlayerRecoveredPayload struct {
	PlayerID PlayerID `json:"playerId"`
	HP       int      `json:"hp"`
}

type PlayerDiedPayload struct {
	PlayerID PlayerID `json:"playerId"`
}

type RescueEndedPayload struct {
	DyingPlayerID PlayerID `json:"dyingPlayerId"`
	Recovered     bool     `json:"recovered"`
}

