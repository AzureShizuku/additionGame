package game

// TargetKind enumerates valid attack target categories. Extra shields cannot be targeted directly.
type TargetKind string

const (
	TargetPlayer TargetKind = "PLAYER"
	TargetShield TargetKind = "SHIELD"
	TargetWine   TargetKind = "WINE"
)

// TargetRef uniquely identifies an attack target (player body, normal shield, or wine).
type TargetRef struct {
	Kind       TargetKind `json:"kind"`
	PlayerID   PlayerID   `json:"playerId"`
	ResourceID ResourceID `json:"resourceId,omitempty"`
}

// DamageAllocation assigns an integer amount of damage to a specific TargetRef (used by Twin Eagles 8,8).
type DamageAllocation struct {
	Target TargetRef `json:"target"`
	Amount int       `json:"amount"`
}

// CommandKind enumerates all authoritative commands accepted by Engine.Apply.
type CommandKind string

const (
	CmdTouch          CommandKind = "TOUCH"
	CmdUseWine        CommandKind = "USE_WINE"
	CmdEndAction      CommandKind = "END_ACTION"
	CmdSelectTargets  CommandKind = "SELECT_TARGETS"
	CmdAllocateDamage CommandKind = "ALLOCATE_DAMAGE"
	CmdSelectCounter  CommandKind = "SELECT_COUNTER"
	CmdRescueWine     CommandKind = "RESCUE_WINE"
	CmdPassRescue     CommandKind = "PASS_RESCUE"
	CmdActivateSkill  CommandKind = "ACTIVATE_SKILL"
	CmdRespondSkill   CommandKind = "RESPOND_SKILL"
)

// Command is the common command envelope processed by Engine.Apply.
// ActorID is passed separately from trusted session/server context, never from the command payload.
type Command struct {
	CommandID       string      `json:"commandId"`
	MatchID         string      `json:"matchId"`
	ExpectedVersion uint64      `json:"expectedVersion"`
	Kind            CommandKind `json:"kind"`

	Touch          *TouchPayload          `json:"touch,omitempty"`
	UseWine        *UseWinePayload        `json:"useWine,omitempty"`
	SelectTargets  *SelectTargetsPayload  `json:"selectTargets,omitempty"`
	AllocateDamage *AllocateDamagePayload `json:"allocateDamage,omitempty"`
	SelectCounter  *SelectCounterPayload  `json:"selectCounter,omitempty"`
	RescueWine     *RescueWinePayload     `json:"rescueWine,omitempty"`
	PassRescue     *PassRescuePayload     `json:"passRescue,omitempty"`
}

type TouchPayload struct {
	Source CounterRef `json:"source"`
	Target CounterRef `json:"target"`
}

type UseWinePayload struct {
	WineID ResourceID `json:"wineId"`
}

type SelectTargetsPayload struct {
	RequestID string      `json:"requestId"`
	Targets   []TargetRef `json:"targets"`
}

type AllocateDamagePayload struct {
	RequestID   string             `json:"requestId"`
	Allocations []DamageAllocation `json:"allocations"`
}

type SelectCounterPayload struct {
	RequestID string     `json:"requestId"`
	Counter   CounterRef `json:"counter"`
}

type RescueWinePayload struct {
	RequestID string     `json:"requestId"`
	WineID    ResourceID `json:"wineId"`
}

type PassRescuePayload struct {
	RequestID string `json:"requestId"`
}
