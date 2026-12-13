package game

import "sort"

// HookPoint enumerates the minimal deterministic extension hooks for future character skills (Section 6.5).
type HookPoint string

const (
	HookOnPrepare     HookPoint = "OnPrepare"
	HookOnActionStart HookPoint = "OnActionStart"
	HookBeforeTouch   HookPoint = "BeforeTouch"
	HookAfterTouch    HookPoint = "AfterTouch"
	HookBeforeDamage  HookPoint = "BeforeDamage"
	HookAfterDamage   HookPoint = "AfterDamage"
	HookOnDying       HookPoint = "OnDying"
	HookOnEnd         HookPoint = "OnEnd"
)

// ReadOnlyContext exposes an immutable snapshot and event context to Skill.Evaluate.
// Skills cannot directly mutate GameState; they return a constrained SkillPlan.
type ReadOnlyContext struct {
	State         GameState
	OwnerID       PlayerID
	CurrentActor  PlayerID
	TargetPlayer  PlayerID
	IncomingDmg   int
	IgnoreShield  bool
}

// SkillPlan describes structured, engine-validated adjustments returned by a Skill.
type SkillPlan struct {
	Triggered        bool
	TouchBudgetDelta int
	DamageDelta      int
	Note             string
}

// Skill is the Go extension interface for character skills (Section 6.5).
// Pure JSON cannot execute arbitrary code; skills are registered in Go.
type Skill interface {
	ID() string
	Priority() int
	Hooks() []HookPoint
	Evaluate(ctx ReadOnlyContext, hook HookPoint) (SkillPlan, error)
}

type skillBinding struct {
	ownerID  PlayerID
	seatDist int
	skill    Skill
}

// RegisterSkill registers a skill on the Registry (typically used for dev-mode test characters or future packs).
func (r *Registry) RegisterSkill(characterID string, s Skill) {
	if r.skillsByChar == nil {
		r.skillsByChar = make(map[string][]Skill)
	}
	r.skillsByChar[characterID] = append(r.skillsByChar[characterID], s)
}

func (r *Registry) skillsForCharacter(characterID string) []Skill {
	if r == nil || r.skillsByChar == nil {
		return nil
	}
	return r.skillsByChar[characterID]
}

// orderedSkillsForHook collects all alive players' skills listening to hook in strict deterministic order:
// priority (ascending) -> seat distance from current TurnIndex -> skillID (lexicographical).
func orderedSkillsForHook(tx *applyTx, hook HookPoint) []skillBinding {
	n := len(tx.state.Players)
	var list []skillBinding
	for offset := 0; offset < n; offset++ {
		idx := (tx.state.TurnIndex + offset) % n
		p := tx.state.Players[idx]
		if p.Life == LifeDead {
			continue
		}
		for _, sk := range tx.reg.skillsForCharacter(p.CharacterID) {
			for _, h := range sk.Hooks() {
				if h == hook {
					list = append(list, skillBinding{
						ownerID:  p.ID,
						seatDist: offset,
						skill:    sk,
					})
					break
				}
			}
		}
	}
	sort.Slice(list, func(i, j int) bool {
		pi, pj := list[i].skill.Priority(), list[j].skill.Priority()
		if pi != pj {
			return pi < pj
		}
		if list[i].seatDist != list[j].seatDist {
			return list[i].seatDist < list[j].seatDist
		}
		return list[i].skill.ID() < list[j].skill.ID()
	})
	return list
}

func runActionStartSkills(tx *applyTx) {
	curID := tx.state.Players[tx.state.TurnIndex].ID
	bindings := orderedSkillsForHook(tx, HookOnActionStart)
	for _, b := range bindings {
		if b.ownerID != curID {
			continue
		}
		plan, err := b.skill.Evaluate(ReadOnlyContext{
			State:        tx.state.Clone(),
			OwnerID:      b.ownerID,
			CurrentActor: curID,
		}, HookOnActionStart)
		if err != nil || !plan.Triggered {
			continue
		}
		if plan.TouchBudgetDelta != 0 {
			nextBudget := tx.state.TouchBudget + plan.TouchBudgetDelta
			if nextBudget < 1 {
				nextBudget = 1
			}
			tx.state.TouchBudget = nextBudget
		}
		tx.emit(EventSkillTriggered, b.ownerID, map[string]any{
			"skillId": b.skill.ID(),
			"hook":    HookOnActionStart,
			"note":    plan.Note,
		})
	}
}

func runBeforeDamageSkills(tx *applyTx, sourceActor PlayerID, targetPlayer PlayerID, dmg int, ignoreShield bool) int {
	bindings := orderedSkillsForHook(tx, HookBeforeDamage)
	effective := dmg
	for _, b := range bindings {
		if b.ownerID != targetPlayer {
			continue
		}
		plan, err := b.skill.Evaluate(ReadOnlyContext{
			State:        tx.state.Clone(),
			OwnerID:      b.ownerID,
			CurrentActor: sourceActor,
			TargetPlayer: targetPlayer,
			IncomingDmg:  effective,
			IgnoreShield: ignoreShield,
		}, HookBeforeDamage)
		if err != nil || !plan.Triggered {
			continue
		}
		effective += plan.DamageDelta
		if effective < 0 {
			effective = 0
		}
		tx.emit(EventSkillTriggered, b.ownerID, map[string]any{
			"skillId": b.skill.ID(),
			"hook":    HookBeforeDamage,
			"note":    plan.Note,
		})
	}
	return effective
}
