package game

import (
	"errors"
	"fmt"
)

// RuleVersion identifies the game rule baseline for replay and protocol compatibility.
const RuleVersion = "v1.0"

// MaxResolutionStepsPerApply is the safety budget for automatic resolution steps within a single Apply call.
// This is a bug/infinite-loop guard, not a gameplay round limit.
const MaxResolutionStepsPerApply = 2048

// RuleConfig holds all configurable gameplay parameters, including ASSUMPTION defaults (A01-A17)
// documented in docs/RULE_DECISIONS.md. It is frozen at match start.
type RuleConfig struct {
	MinPlayers int `json:"minPlayers"` // A14: 2
	MaxPlayers int `json:"maxPlayers"` // A14: 4

	DefaultMaxHP       int    `json:"defaultMaxHp"`       // 4
	InitialCounters    [2]int `json:"initialCounters"`    // [1, 1]
	DefaultTouchBudget int    `json:"defaultTouchBudget"` // 1

	// A01: Telekinesis (2,2) damage amount (ignores normal & extra shields).
	TelekinesisDamage int `json:"telekinesisDamage"`

	// A02: Each valid single_6 trigger adds a new wine bottle with unique ID; leaving 6 clears all.
	StackWinePerCounter bool `json:"stackWinePerCounter"`

	// A03: Max normal shields per counter (1). Re-triggering 5 when shield exists is a no-op.
	MaxNormalShieldPerCounter int `json:"maxNormalShieldPerCounter"`

	// A04: Fortress (5,5) repairs both 5 counters to 1 normal shield each and grants +1 extra shield.
	FortressRepairBothCounters bool `json:"fortressRepairBothCounters"`
	FortressExtraShieldGain    int  `json:"fortressExtraShieldGain"`

	// A05: Bull Charge (6,6) heals self immediately by 2 (capped at MaxHP) before attacking, no wine added.
	BullHealAmount       int  `json:"bullHealAmount"`
	BullHealBeforeAttack bool `json:"bullHealBeforeAttack"`

	// A06: Hook (9) swaps triggering counter with chosen opponent counter; any side receiving 5 gets normal shield.
	HookGrantShieldOnFive bool `json:"hookGrantShieldOnFive"`

	// A07 (CONFIRMED): Wine is actively usable immediately upon obtaining (including same action phase)
	// whenever HP < MaxHP, until consumed, destroyed, or leaving 6.
	WineActiveFromNextOwnAction bool `json:"wineActiveFromNextOwnAction"`

	// A08: Bull Charge allows self targeting; multi-target effects require max targets when available.
	BullAllowSelfTarget                  bool `json:"bullAllowSelfTarget"`
	RequireMaxMultiTargetsWhenAvailable  bool `json:"requireMaxMultiTargetsWhenAvailable"`

	// A09: Direct normal-shield targets resolve before other targets in multi-target effects.
	ResolveDirectShieldTargetsFirst bool `json:"resolveDirectShieldTargetsFirst"`

	// A10: Order in which normal shields on counters absorb damage to player body ([0, 1]).
	ShieldConsumeOrder [2]int `json:"shieldConsumeOrder"`

	// A11: A single rescuing player may use multiple wines consecutively before passing to next seat.
	AllowConsecutiveRescueBySamePlayer bool `json:"allowConsecutiveRescueBySamePlayer"`

	// A12: Free-for-all win/draw check immediately upon death.
	ImmediateWinCheckOnDeath bool `json:"immediateWinCheckOnDeath"`

	// A13: Explicit END_ACTION required after mandatory touch; PREPARE/END auto-advance without skills.
	ExplicitEndAction bool `json:"explicitEndAction"`

	// A15: Non-touch value changes that keep the same value do not clear bound resources.
	KeepResourcesWhenUnchanged bool `json:"keepResourcesWhenUnchanged"`

	// A16: Sniper (5,8) with source resulting in 5 grants normal shield before sniper attack.
	SniperShieldBeforeAttack bool `json:"sniperShieldBeforeAttack"`

	// A17: Initial or non-touch digit changes do not trigger digit/combo effects by default.
	NonTouchTriggersEffects bool `json:"nonTouchTriggersEffects"`
}

// DefaultRuleConfig returns the v1.0 baseline rule configuration (including A01-A17 ASSUMPTION defaults).
func DefaultRuleConfig() RuleConfig {
	return RuleConfig{
		MinPlayers:                          2,
		MaxPlayers:                          4,
		DefaultMaxHP:                        4,
		InitialCounters:                     [2]int{1, 1},
		DefaultTouchBudget:                  1,
		TelekinesisDamage:                   1,
		StackWinePerCounter:                 true,
		MaxNormalShieldPerCounter:           1,
		FortressRepairBothCounters:          true,
		FortressExtraShieldGain:             1,
		BullHealAmount:                      2,
		BullHealBeforeAttack:                true,
		HookGrantShieldOnFive:               true,
		WineActiveFromNextOwnAction:         false,
		BullAllowSelfTarget:                 true,
		RequireMaxMultiTargetsWhenAvailable: true,
		ResolveDirectShieldTargetsFirst:     true,
		ShieldConsumeOrder:                  [2]int{0, 1},
		AllowConsecutiveRescueBySamePlayer:  true,
		ImmediateWinCheckOnDeath:            true,
		ExplicitEndAction:                   true,
		KeepResourcesWhenUnchanged:          true,
		SniperShieldBeforeAttack:            true,
		NonTouchTriggersEffects:             false,
	}
}

// ErrorCode is a stable machine-readable error code matching Section 9.5 of the design doc.
type ErrorCode string

const (
	ErrInvalidCommand          ErrorCode = "INVALID_COMMAND"
	ErrInvalidCounter          ErrorCode = "INVALID_COUNTER"
	ErrNotYourTurn             ErrorCode = "NOT_YOUR_TURN"
	ErrWrongPhase              ErrorCode = "WRONG_PHASE"
	ErrTouchRequired           ErrorCode = "TOUCH_REQUIRED"
	ErrTouchLimitReached       ErrorCode = "TOUCH_LIMIT_REACHED"
	ErrPendingActionRequired   ErrorCode = "PENDING_ACTION_REQUIRED"
	ErrRequestExpired          ErrorCode = "REQUEST_EXPIRED"
	ErrInvalidTarget           ErrorCode = "INVALID_TARGET"
	ErrDuplicateTarget         ErrorCode = "DUPLICATE_TARGET"
	ErrInvalidAllocation       ErrorCode = "INVALID_ALLOCATION"
	ErrResourceNotFound        ErrorCode = "RESOURCE_NOT_FOUND"
	ErrWineNotAvailable        ErrorCode = "WINE_NOT_AVAILABLE"
	ErrStaleVersion            ErrorCode = "STALE_VERSION"
	ErrMatchMismatch           ErrorCode = "MATCH_MISMATCH"
	ErrMatchFinished           ErrorCode = "MATCH_FINISHED"
	ErrInternalResolutionLimit ErrorCode = "INTERNAL_RESOLUTION_LIMIT"
	ErrInvariantViolation      ErrorCode = "INVARIANT_VIOLATION"
)

// GameError represents a structured domain error returned by the rules engine.
type GameError struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
}

func (e *GameError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func newGameError(code ErrorCode, format string, args ...any) *GameError {
	return &GameError{
		Code:    code,
		Message: fmt.Sprintf(format, args...),
	}
}

// ErrorCodeOf extracts the ErrorCode from an error, returning empty string if it is not a *GameError.
func ErrorCodeOf(err error) ErrorCode {
	var ge *GameError
	if errors.As(err, &ge) {
		return ge.Code
	}
	return ""
}
