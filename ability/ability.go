// Package ability ...
package ability

import "github.com/goplease-game/game-server/ability/status"

// ID represents the unique identifier string for an ability.
type ID string

// Type defines the classification of the ability (e.g., Skill or Spell).
type Type int

// Ability type classifications.
const (
	Skill Type = iota + 1
	Spell
)

// ActivationType defines how an ability is targeted and triggered by the player.
type ActivationType string

// Supported activation and targeting mechanisms for abilities.
const (
	Instant          ActivationType = "instant"
	SelectAlly       ActivationType = "select_ally"
	SelectAllyOrSelf ActivationType = "select_ally_or_self"
	SelectEnemy      ActivationType = "select_enemy"
	SelectAnyUnit    ActivationType = "select_any_unit"
	SelectFreeCell   ActivationType = "select_free_cell"
	SelectAny        ActivationType = "select_any"
)

// AreaType defines the geometric shape of an ability's area of effect.
type AreaType string

// Supported area of effect shapes.
const (
	AreaLine   AreaType = "line"
	AreaCircle AreaType = "circle"
)

// TargetMode defines the filtering rules for valid units affected by an ability.
type TargetMode string

// Supported targeting filtration modes.
const (
	TargetSelf           TargetMode = "self"
	TargetAllies         TargetMode = "allies"
	TargetAlliesAndSelf  TargetMode = "allies_and_self"
	TargetEnemies        TargetMode = "enemies"
	TargetEnemiesAndSelf TargetMode = "enemies_and_self"
	TargetAny            TargetMode = "any"
	TargetAnyAndSelf     TargetMode = "any_and_self"
	// TargetCorpses takes only a corpse, friendly or enemy, as the target.
	TargetCorpses TargetMode = "corpses"
)

// AttackReq is the attack type a unit must have to take the ability.
type AttackReq string

// Supported attack requirements.
const (
	AttackAny    AttackReq = "any"
	AttackMelee  AttackReq = "melee"
	AttackRanged AttackReq = "ranged"
)

// Kind tells which unit slot an ability fits: the basic attack slot,
// an active slot or the passive slot.
type Kind string

// Supported ability kinds.
const (
	KindBasic   Kind = "basic"
	KindActive  Kind = "active"
	KindPassive Kind = "passive"
)

// Ability defines the complete configuration, combat rules, and metadata of a game ability.
type Ability struct {
	ID        ID   `json:"id"`
	// Base is the arena's ability this one is made after, "" for the arena's
	// own. It has that one's picture and effect, and its handler if it has
	// none of its own.
	Base      ID   `json:"base,omitempty"`
	Type      Type `json:"type"`
	IsPassive bool `json:"is_passive"`
	// AttackReq limits the ability to melee or ranged units.
	// Empty means any unit can take it, see Requirement.
	AttackReq   AttackReq `json:"attack_req,omitempty"`
	// Level is the level of an ability that has them, 1 to MaxLevel; 0 for the
	// arena's own.
	Level       int       `json:"level,omitempty"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Cooldown    int       `json:"cooldown"`
	// PerRound makes the ability work at most once per round: its cooldown
	// lasts until the next round starts instead of ticking down at the end
	// of the unit's own turns. A PerRound ability always has Cooldown 1:
	// the cooldown only marks it as used this round.
	PerRound   bool   `json:"per_round,omitempty"`
	DamageHint string `json:"damage_hint"`

	Range      int            `json:"range"`
	TargetMode TargetMode     `json:"target_mode"`
	Activation ActivationType `json:"activation"`
	Area       AreaType       `json:"area"`
	AreaRadius int            `json:"area_radius"`

	// TargetsCorpses reports whether the ability can hit or move corpses,
	// both friendly and enemy, regardless of TargetMode.
	TargetsCorpses bool `json:"targets_corpses"`

	// Looks is what its picture and effect are found by, if they are not those of Base.
	Looks ID `json:"-"`

	// Tags say what the ability does, see Tag. Filled in by ByID.
	Tags []Tag `json:"tags,omitempty"`

	Effect Effect `json:"effect"`
}

// Effect describes the mechanical changes applied to targets upon ability execution.
type Effect struct {
	HealHP        int `json:"heal_hp"`
	AddHP         int `json:"add_hp"`
	AddShield     int `json:"add_shield"`
	AddAP         int `json:"add_ap"`
	AddAtk        int `json:"add_atk"`
	DealDamage    int `json:"deal_damage"`
	DealAltDamage int `json:"deal_alt_damage"`
	BonusDamage   int `json:"bonus_damage"`
	// Pull is how many cells the target is pulled towards the caster.
	Pull        int         `json:"pull"`
	ApplyStatus status.Type `json:"apply_status"`
	// StatusValue is how much stronger than usual the status is, StatusTurns how
	// much longer it lasts.
	StatusValue int `json:"status_value,omitempty"`
	StatusTurns int `json:"status_turns,omitempty"`
}

// ByID retrieves an Ability by its identifier, from the arena's register or
// the adventure's; one of those may be at a level, see AtLevel.
// It populates and returns the Ability with the requested ID embedded.
func ByID(id ID) Ability {
	s, ok := abilities[id]
	if ok {
		s.ID = id
		s.Tags = tags[id]

		return s
	}

	return leveled[id]
}

// Exists reports whether id is a registered ability of the arena.
func Exists(id ID) bool {
	_, ok := abilities[id]
	return ok
}

// All returns every registered ability of the arena in catalog order: basic attacks
// first, then the rest grouped as they were designed.
func All() []Ability {
	all := make([]Ability, len(catalogOrder))
	for i, id := range catalogOrder {
		all[i] = ByID(id)
	}

	return all
}

// catalogOrder lists every registered ability once, in the order the
// catalog shows them.
var catalogOrder = []ID{
	BasicMeleeAttack, BasicRangeAttack, BasicMagicAttack,
	Fortify, Provoke, ShieldBash, UndyingWill,
	BattleCry, IdolihuSpin, PowerPush, Frenzy,
	PiercingShot, HuntersMark, HamstringShot, CoverFire,
	ShadowStep, GangUp, Eliminate, Opportunity,
	Translocation, TimeWarp, Purge, FocusField,
	Heal, Equalize, Purify, BottomlessVial,
	VenomBlade, Haste, Disrupt, Executioner, Bodyguard, SteadyAim,
	GrapplingHook, CorpseExplosion, Fireball,
}

// Picture returns the ability whose picture and effect this one has: its
// Looks, its Base, or itself.
func (a Ability) Picture() ID {
	if a.Looks != Unknown {
		return a.Looks
	}
	if a.Base != Unknown {
		return a.Base
	}

	return a.ID
}

// Reach returns how many cells away a passive works: its range or, for one
// that works all round, its radius.
func (a Ability) Reach() int {
	return max(a.Range, a.AreaRadius)
}

// Kind returns which unit slot the ability fits.
func (a Ability) Kind() Kind {
	switch {
	case a.IsBasicAttack():
		return KindBasic
	case a.IsPassive:
		return KindPassive
	default:
		return KindActive
	}
}

// Requirement returns the attack type a unit needs to take the ability.
func (a Ability) Requirement() AttackReq {
	if a.AttackReq == "" {
		return AttackAny
	}

	return a.AttackReq
}

// IsBasicAttack returns true if the ability corresponds to one of the default weapon attack actions.
func (a Ability) IsBasicAttack() bool {
	switch a.ID.Plain() {
	case BasicMeleeAttack, BasicRangeAttack, BasicMagicAttack, AdventureBite:
		return true
	}

	return false
}

// IsDirectDamage returns true if the ability deals targeted single-unit damage.
func (a Ability) IsDirectDamage() bool {
	if a.IsBasicAttack() {
		return true
	}

	if a.Activation == SelectEnemy && a.Effect.DealDamage != 0 {
		return true
	}

	return false
}
