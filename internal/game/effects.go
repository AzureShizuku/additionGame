package game

// EffectKind categorizes digit and combo effects (Section 6.5).
type EffectKind string

const (
	EffectDamage   EffectKind = "DAMAGE"
	EffectShield   EffectKind = "SHIELD"
	EffectWine     EffectKind = "WINE"
	EffectSwap     EffectKind = "SWAP"
	EffectFortress EffectKind = "FORTRESS"
	EffectBull     EffectKind = "BULL"
	EffectSplit    EffectKind = "SPLIT"
)

// EffectSpec defines a single-digit or two-digit combo effect declaratively.
type EffectSpec struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Kind            EffectKind `json:"kind"`
	Damage          int        `json:"damage,omitempty"`
	MaxTargets      int        `json:"maxTargets,omitempty"`
	IgnoreShield    bool       `json:"ignoreShield,omitempty"`
	AllowSelfTarget bool       `json:"allowSelfTarget,omitempty"`
	IsCombo         bool       `json:"isCombo"`
}

// ComboKey is the canonical sorted pair of digits (Low <= High).
type ComboKey struct {
	Low  int
	High int
}

// NewComboKey returns the canonical sorted ComboKey for two counter digits.
func NewComboKey(a, b int) ComboKey {
	if a <= b {
		return ComboKey{Low: a, High: b}
	}
	return ComboKey{Low: b, High: a}
}

// Registry holds immutable single-digit, combo, and optional character skill definitions.
type Registry struct {
	byID         map[string]EffectSpec
	singles      map[int]EffectSpec
	combos       map[ComboKey]EffectSpec
	skillsByChar map[string][]Skill
}

// DefaultRegistry builds the complete v1.0 single (7) and combo (14) effect registry
// strictly matching Sections 3.2 and 3.3 of docs/AdditionGame_Design.md.
func DefaultRegistry(cfg RuleConfig) *Registry {
	r := &Registry{
		byID:    make(map[string]EffectSpec, 21),
		singles: make(map[int]EffectSpec, 7),
		combos:  make(map[ComboKey]EffectSpec, 14),
	}

	// Section 3.2: Single-digit effects (1, 2, 3 have no base single effect).
	singles := map[int]EffectSpec{
		0: {ID: "single_0", Name: "拳头", Kind: EffectDamage, Damage: 1, MaxTargets: 1},
		4: {ID: "single_4", Name: "刀", Kind: EffectDamage, Damage: 1, MaxTargets: 1},
		5: {ID: "single_5", Name: "护盾", Kind: EffectShield},
		6: {ID: "single_6", Name: "酒", Kind: EffectWine},
		7: {ID: "single_7", Name: "钻头", Kind: EffectDamage, Damage: 1, MaxTargets: 1},
		8: {ID: "single_8", Name: "手枪", Kind: EffectDamage, Damage: 1, MaxTargets: 1},
		9: {ID: "single_9", Name: "钩子", Kind: EffectSwap, MaxTargets: 1},
	}
	for d, spec := range singles {
		r.singles[d] = spec
		r.byID[spec.ID] = spec
	}

	// Section 3.3: 14 Combo effects (canonical sorted pair).
	combos := map[ComboKey]EffectSpec{
		NewComboKey(1, 1): {ID: "combo_1_1", Name: "回旋镖", Kind: EffectDamage, Damage: 1, MaxTargets: 2, IsCombo: true},
		NewComboKey(2, 2): {ID: "combo_2_2", Name: "念力", Kind: EffectDamage, Damage: cfg.TelekinesisDamage, MaxTargets: 1, IgnoreShield: true, IsCombo: true},
		NewComboKey(3, 3): {ID: "combo_3_3", Name: "疯狂乱抓", Kind: EffectDamage, Damage: 1, MaxTargets: 1, IsCombo: true},
		NewComboKey(4, 4): {ID: "combo_4_4", Name: "二刀流", Kind: EffectDamage, Damage: 2, MaxTargets: 1, IsCombo: true},
		NewComboKey(5, 5): {ID: "combo_5_5", Name: "铜墙铁壁", Kind: EffectFortress, IsCombo: true},
		NewComboKey(6, 6): {ID: "combo_6_6", Name: "金牛撞击", Kind: EffectBull, Damage: 1, MaxTargets: 1, AllowSelfTarget: cfg.BullAllowSelfTarget, IsCombo: true},
		NewComboKey(7, 7): {ID: "combo_7_7", Name: "奥迪双钻", Kind: EffectDamage, Damage: 2, MaxTargets: 1, IsCombo: true},
		NewComboKey(8, 8): {ID: "combo_8_8", Name: "双枪沙鹰", Kind: EffectSplit, Damage: 2, MaxTargets: 2, IsCombo: true},
		NewComboKey(1, 8): {ID: "combo_1_8", Name: "刺刀AK", Kind: EffectDamage, Damage: 2, MaxTargets: 1, IsCombo: true},
		NewComboKey(4, 8): {ID: "combo_4_8", Name: "机枪", Kind: EffectDamage, Damage: 1, MaxTargets: 2, IsCombo: true},
		NewComboKey(5, 8): {ID: "combo_5_8", Name: "狙击", Kind: EffectDamage, Damage: 2, MaxTargets: 1, IsCombo: true},
		NewComboKey(6, 8): {ID: "combo_6_8", Name: "消音枪", Kind: EffectDamage, Damage: 1, MaxTargets: 1, IgnoreShield: true, IsCombo: true},
		NewComboKey(0, 8): {ID: "combo_0_8", Name: "榴弹", Kind: EffectDamage, Damage: 2, MaxTargets: 1, IsCombo: true},
		NewComboKey(0, 0): {ID: "combo_0_0", Name: "乱拳", Kind: EffectDamage, Damage: 2, MaxTargets: 1, IsCombo: true},
	}
	for key, spec := range combos {
		r.combos[key] = spec
		r.byID[spec.ID] = spec
	}

	return r
}

func (r *Registry) LookupByID(id string) (EffectSpec, bool) {
	spec, ok := r.byID[id]
	return spec, ok
}

func (r *Registry) LookupSingle(digit int) (EffectSpec, bool) {
	spec, ok := r.singles[digit]
	return spec, ok
}

func (r *Registry) LookupCombo(a, b int) (EffectSpec, bool) {
	spec, ok := r.combos[NewComboKey(a, b)]
	return spec, ok
}

// ResolveTriggeredEffects returns the ordered list of effects triggered by a completed touch.
// Rules (Sections 3.2, 3.3, 3.4, A16):
//   - If the sorted counter pair matches a combo, the combo suppresses single-digit effects,
//     EXCEPT Sniper (5,8): when the touched source counter's new value is 5, normal shield (single_5)
//     is also granted (before Sniper attack per A16).
//   - Otherwise, only the touched source counter's new value is checked against the single-digit table.
func (r *Registry) ResolveTriggeredEffects(counters [2]int, sourceNewVal int, cfg RuleConfig) []EffectSpec {
	if combo, ok := r.LookupCombo(counters[0], counters[1]); ok {
		if combo.ID == "combo_5_8" && sourceNewVal == 5 {
			shieldSpec := r.singles[5]
			if cfg.SniperShieldBeforeAttack {
				return []EffectSpec{shieldSpec, combo}
			}
			return []EffectSpec{combo, shieldSpec}
		}
		return []EffectSpec{combo}
	}
	if single, ok := r.LookupSingle(sourceNewVal); ok {
		return []EffectSpec{single}
	}
	return nil
}
