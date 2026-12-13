package game

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// Phase represents the orthogonal turn phase FSM (Section 6.1).
type Phase string

const (
	PhasePrepare Phase = "PREPARE"
	PhaseAction  Phase = "ACTION"
	PhaseEnd     Phase = "END"
)

// LifeStatus represents a player's life state: ALIVE -> DYING -> ALIVE|DEAD.
type LifeStatus string

const (
	LifeAlive LifeStatus = "ALIVE"
	LifeDying LifeStatus = "DYING"
	LifeDead  LifeStatus = "DEAD"
)

// MatchStatus represents whether the match is still in progress or finished.
type MatchStatus string

const (
	MatchRunning  MatchStatus = "RUNNING"
	MatchFinished MatchStatus = "FINISHED"
)

type PlayerID string
type ResourceID string

// CounterRef identifies a specific counter slot (Index must be 0 or 1).
type CounterRef struct {
	PlayerID PlayerID `json:"playerId"`
	Index    int      `json:"index"`
}

// Shield is a normal shield resource bound to a counter whose value is 5.
type Shield struct {
	ID ResourceID `json:"id"`
}

// Wine is a wine resource bound to a counter whose value is 6.
type Wine struct {
	ID                  ResourceID `json:"id"`
	AvailableFromAction uint64     `json:"availableFromAction"`
}

// Counter holds a single digit [0,9] and its independently tracked bound resources.
type Counter struct {
	Value  int     `json:"value"`
	Shield *Shield `json:"shield,omitempty"`
	Wines  []Wine  `json:"wines,omitempty"`
}

func (c Counter) Clone() Counter {
	out := Counter{
		Value: c.Value,
	}
	if c.Shield != nil {
		sh := *c.Shield
		out.Shield = &sh
	}
	if len(c.Wines) > 0 {
		out.Wines = make([]Wine, len(c.Wines))
		copy(out.Wines, c.Wines)
	}
	return out
}

// SkillValue is a closed serializable value type for future character skill state.
type SkillValue struct {
	IntVal  *int    `json:"intVal,omitempty"`
	BoolVal *bool   `json:"boolVal,omitempty"`
	StrVal  *string `json:"strVal,omitempty"`
}

func (sv SkillValue) Clone() SkillValue {
	var out SkillValue
	if sv.IntVal != nil {
		v := *sv.IntVal
		out.IntVal = &v
	}
	if sv.BoolVal != nil {
		v := *sv.BoolVal
		out.BoolVal = &v
	}
	if sv.StrVal != nil {
		v := *sv.StrVal
		out.StrVal = &v
	}
	return out
}

// Player holds the authoritative state of a single seat.
type Player struct {
	ID            PlayerID              `json:"id"`
	Name          string                `json:"name"`
	CharacterID   string                `json:"characterId"`
	HP            int                   `json:"hp"`
	MaxHP         int                   `json:"maxHp"`
	Life          LifeStatus            `json:"life"`
	Counters      [2]Counter            `json:"counters"`
	ExtraShields  int                   `json:"extraShields"`
	ActionOrdinal uint64                `json:"actionOrdinal"`
	SkillState    map[string]SkillValue `json:"skillState,omitempty"`
}

func (p Player) Clone() Player {
	out := p
	out.Counters[0] = p.Counters[0].Clone()
	out.Counters[1] = p.Counters[1].Clone()
	if len(p.SkillState) > 0 {
		out.SkillState = make(map[string]SkillValue, len(p.SkillState))
		for k, v := range p.SkillState {
			out.SkillState[k] = v.Clone()
		}
	} else {
		out.SkillState = nil
	}
	return out
}

// MatchResult records the terminal outcome of a finished match.
type MatchResult struct {
	WinnerID PlayerID `json:"winnerId,omitempty"`
	IsDraw   bool     `json:"isDraw"`
	Reason   string   `json:"reason"`
}

// RNGState is a deterministic, serializable PRNG state (SplitMix64).
// Never relies on global math/rand or wall-clock time.
type RNGState struct {
	Seed      uint64 `json:"seed"`
	State     uint64 `json:"state"`
	Algorithm string `json:"algorithm"`
}

func newRNGState(seed uint64) RNGState {
	return RNGState{
		Seed:      seed,
		State:     seed,
		Algorithm: "splitmix64-v1",
	}
}

// NextUint64 advances the deterministic SplitMix64 generator.
func (r *RNGState) NextUint64() uint64 {
	r.State += 0x9e3779b97f4a7c15
	z := r.State
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// Intn returns a deterministic pseudo-random integer in [0, n).
func (r *RNGState) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextUint64() % uint64(n))
}

// GameState is the complete, serializable, authoritative state of a match.
type GameState struct {
	MatchID      string            `json:"matchId"`
	RuleVersion  string            `json:"ruleVersion"`
	RuleConfig   RuleConfig        `json:"ruleConfig"`
	Status       MatchStatus       `json:"status"`
	Players      []Player          `json:"players"`
	TurnIndex    int               `json:"turnIndex"`
	TurnNumber   uint64            `json:"turnNumber"`
	RoundNumber  uint64            `json:"roundNumber"`
	Phase        Phase             `json:"phase"`
	TouchBudget  int               `json:"touchBudget"`
	TouchUsed    int               `json:"touchUsed"`
	Version      uint64            `json:"version"`
	LastEventSeq uint64            `json:"lastEventSeq"`
	NextID       uint64            `json:"nextId"`
	Stack        []ResolutionFrame `json:"stack,omitempty"`
	Pending      *PendingAction    `json:"pending,omitempty"`
	Result       *MatchResult      `json:"result,omitempty"`
	RNG          RNGState          `json:"rng"`
}

// Clone returns a deep copy of GameState so callers/transactions cannot alias internal slices or pointers.
func (s GameState) Clone() GameState {
	out := s
	if len(s.Players) > 0 {
		out.Players = make([]Player, len(s.Players))
		for i := range s.Players {
			out.Players[i] = s.Players[i].Clone()
		}
	}
	if len(s.Stack) > 0 {
		out.Stack = make([]ResolutionFrame, len(s.Stack))
		for i := range s.Stack {
			out.Stack[i] = s.Stack[i].Clone()
		}
	} else {
		out.Stack = nil
	}
	if s.Pending != nil {
		p := s.Pending.Clone()
		out.Pending = &p
	}
	if s.Result != nil {
		res := *s.Result
		out.Result = &res
	}
	return out
}

func (s *GameState) playerIndexByID(id PlayerID) int {
	for i := range s.Players {
		if s.Players[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *GameState) nextResourceID(prefix string) ResourceID {
	s.NextID++
	return ResourceID(fmt.Sprintf("%s_%d", prefix, s.NextID))
}

func (s *GameState) nextInternalID(prefix string) string {
	s.NextID++
	return fmt.Sprintf("%s_%d", prefix, s.NextID)
}

// CanonicalHash computes a deterministic SHA-256 hash over the canonical JSON representation of GameState.
// Go's encoding/json deterministically sorts map keys and uses fixed struct field order.
func (s GameState) CanonicalHash() (string, error) {
	b, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// ValidateInvariants enforces all commit-boundary invariants specified in Section 12.2.
func (s *GameState) ValidateInvariants() error {
	if len(s.Players) < s.RuleConfig.MinPlayers || len(s.Players) > s.RuleConfig.MaxPlayers {
		return newGameError(ErrInvariantViolation, "player count %d outside [%d,%d]", len(s.Players), s.RuleConfig.MinPlayers, s.RuleConfig.MaxPlayers)
	}
	if s.TurnIndex < 0 || s.TurnIndex >= len(s.Players) {
		return newGameError(ErrInvariantViolation, "turnIndex %d out of range", s.TurnIndex)
	}
	if s.TouchBudget < 0 || s.TouchUsed < 0 || s.TouchUsed > s.TouchBudget {
		return newGameError(ErrInvariantViolation, "invalid touch counters: used=%d budget=%d", s.TouchUsed, s.TouchBudget)
	}

	seenPlayers := make(map[PlayerID]struct{}, len(s.Players))
	seenResources := make(map[ResourceID]struct{})

	for _, p := range s.Players {
		if p.ID == "" {
			return newGameError(ErrInvariantViolation, "empty player ID")
		}
		if _, dup := seenPlayers[p.ID]; dup {
			return newGameError(ErrInvariantViolation, "duplicate player ID %q", p.ID)
		}
		seenPlayers[p.ID] = struct{}{}

		if p.MaxHP <= 0 {
			return newGameError(ErrInvariantViolation, "player %s has non-positive maxHP %d", p.ID, p.MaxHP)
		}
		if p.HP > p.MaxHP {
			return newGameError(ErrInvariantViolation, "player %s HP %d exceeds MaxHP %d", p.ID, p.HP, p.MaxHP)
		}
		if p.ExtraShields < 0 {
			return newGameError(ErrInvariantViolation, "player %s has negative extraShields %d", p.ID, p.ExtraShields)
		}

		switch p.Life {
		case LifeAlive:
			if p.HP <= 0 {
				return newGameError(ErrInvariantViolation, "alive player %s has HP %d <= 0", p.ID, p.HP)
			}
		case LifeDying:
			if p.HP > 0 {
				return newGameError(ErrInvariantViolation, "dying player %s has HP %d > 0", p.ID, p.HP)
			}
		case LifeDead:
			// Dead players must have no remaining resources (A12).
			if p.ExtraShields != 0 {
				return newGameError(ErrInvariantViolation, "dead player %s still has extra shields", p.ID)
			}
			for ci, c := range p.Counters {
				if c.Shield != nil || len(c.Wines) > 0 {
					return newGameError(ErrInvariantViolation, "dead player %s counter %d still has bound resources", p.ID, ci)
				}
			}
		default:
			return newGameError(ErrInvariantViolation, "player %s has unknown life status %q", p.ID, p.Life)
		}

		for ci, c := range p.Counters {
			if c.Value < 0 || c.Value > 9 {
				return newGameError(ErrInvariantViolation, "player %s counter %d value %d out of [0,9]", p.ID, ci, c.Value)
			}
			if c.Shield != nil {
				if c.Value != 5 {
					return newGameError(ErrInvariantViolation, "player %s counter %d has shield on value %d != 5", p.ID, ci, c.Value)
				}
				if c.Shield.ID == "" {
					return newGameError(ErrInvariantViolation, "player %s counter %d has empty shield ID", p.ID, ci)
				}
				if _, dup := seenResources[c.Shield.ID]; dup {
					return newGameError(ErrInvariantViolation, "duplicate resource ID %q", c.Shield.ID)
				}
				seenResources[c.Shield.ID] = struct{}{}
			}
			if len(c.Wines) > 0 {
				if c.Value != 6 {
					return newGameError(ErrInvariantViolation, "player %s counter %d has %d wines on value %d != 6", p.ID, ci, len(c.Wines), c.Value)
				}
				for _, w := range c.Wines {
					if w.ID == "" {
						return newGameError(ErrInvariantViolation, "player %s counter %d has empty wine ID", p.ID, ci)
					}
					if _, dup := seenResources[w.ID]; dup {
						return newGameError(ErrInvariantViolation, "duplicate resource ID %q", w.ID)
					}
					seenResources[w.ID] = struct{}{}
				}
			}
		}
	}

	if s.Status == MatchFinished {
		if s.Pending != nil {
			return newGameError(ErrInvariantViolation, "finished match still has pending action")
		}
		if len(s.Stack) > 0 {
			return newGameError(ErrInvariantViolation, "finished match still has %d stack frames", len(s.Stack))
		}
		if s.Result == nil {
			return newGameError(ErrInvariantViolation, "finished match missing result")
		}
		return nil
	}

	if s.Pending != nil {
		if len(s.Stack) == 0 {
			return newGameError(ErrInvariantViolation, "pending action %s has empty resolution stack", s.Pending.RequestID)
		}
		top := s.Stack[len(s.Stack)-1]
		if top.ID != s.Pending.FrameID {
			return newGameError(ErrInvariantViolation, "pending action frame %s does not match top frame %s", s.Pending.FrameID, top.ID)
		}
		if s.Pending.ActorID == "" || s.playerIndexByID(s.Pending.ActorID) < 0 {
			return newGameError(ErrInvariantViolation, "pending action has invalid actor %q", s.Pending.ActorID)
		}
	} else if len(s.Stack) == 0 {
		// At rest without pending or stack, must be at an active player's ACTION phase.
		cur := s.Players[s.TurnIndex]
		if cur.Life != LifeAlive {
			return newGameError(ErrInvariantViolation, "idle running match has non-alive current player %s (%s)", cur.ID, cur.Life)
		}
		if s.Phase != PhaseAction {
			return newGameError(ErrInvariantViolation, "idle running match stopped in phase %s instead of ACTION", s.Phase)
		}
	}

	return nil
}
