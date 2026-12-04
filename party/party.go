// Package party describes a player's party: six units the player builds
// from a shared ability catalog, and the rules a party must follow to be
// taken into battle.
//
// The package holds data and rules only. It is shared by the game server,
// which builds units from a party, and the content server, which stores
// parties and checks them on every change.
package party

import (
	"slices"
	"strings"

	"github.com/goplease-game/game-server/ability"
)

// Size is the number of units in a party.
const Size = 6

// Text limits, in characters.
const (
	MaxNameLen        = 16
	MaxDescriptionLen = 255
)

// AttackType is a unit's attack type. It sets the unit's range and basic
// attack, and limits which abilities the unit can take.
type AttackType string

// Supported attack types.
const (
	Melee  AttackType = "melee"
	Ranged AttackType = "ranged"
)

// Valid reports whether t is a known attack type.
func (t AttackType) Valid() bool {
	return t == Melee || t == Ranged
}

// AttackStyle is how a ranged unit's basic attack looks. It changes
// nothing in battle yet. Melee units are always physical.
type AttackStyle string

// Supported attack styles.
const (
	Physical AttackStyle = "physical"
	Magic    AttackStyle = "magic"
)

// Valid reports whether s is a known attack style.
func (s AttackStyle) Valid() bool {
	return s == Physical || s == Magic
}

// Slot is one of a unit's ability slots. The basic attack has no slot:
// it follows from the attack type and style.
type Slot string

// Unit ability slots.
const (
	Active1 Slot = "active_1"
	Active2 Slot = "active_2"
	Active3 Slot = "active_3"
	Passive Slot = "passive"
)

// Slots lists every ability slot of a unit, in display order.
var Slots = []Slot{Active1, Active2, Active3, Passive}

// Valid reports whether s is a known ability slot.
func (s Slot) Valid() bool {
	return slices.Contains(Slots, s)
}

// Kind returns the ability kind the slot takes.
func (s Slot) Kind() ability.Kind {
	if s == Passive {
		return ability.KindPassive
	}

	return ability.KindActive
}

// Unit is one unit of a party.
type Unit struct {
	// Slot is the unit's place in the party, 1 to Size.
	Slot        int         `json:"slot"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Portrait    string      `json:"portrait"`
	AttackType  AttackType  `json:"attack_type"`
	AttackStyle AttackStyle `json:"attack_style"`
	HP          int         `json:"hp"`
	ATK         int         `json:"atk"`
	MP          int         `json:"mp"`

	// Abilities maps an ability slot to the ability in it.
	// A missing slot is empty.
	Abilities map[Slot]ability.ID `json:"abilities"`
}

// Sanitize trims text, drops empty ability slots and makes a melee unit's
// attack style physical. An unset style of a ranged unit becomes physical.
func (u *Unit) Sanitize() {
	u.Name = strings.TrimSpace(u.Name)
	u.Description = strings.TrimSpace(u.Description)
	u.Portrait = strings.TrimSpace(u.Portrait)

	if u.AttackType == Melee || u.AttackStyle == "" {
		u.AttackStyle = Physical
	}

	for s, id := range u.Abilities {
		if id == "" {
			delete(u.Abilities, s)
		}
	}
}

// Range returns the unit's attack range.
func (u *Unit) Range() int {
	if u.AttackType == Ranged {
		return RangedRange
	}

	return MeleeRange
}

// BasicAttack returns the unit's basic attack.
func (u *Unit) BasicAttack() ability.ID {
	switch {
	case u.AttackType == Melee:
		return ability.BasicMeleeAttack
	case u.AttackStyle == Magic:
		return ability.BasicMagicAttack
	default:
		return ability.BasicRangeAttack
	}
}

// AbilityIDs returns the unit's basic attack followed by the abilities in
// its filled slots, in slot order.
func (u *Unit) AbilityIDs() []ability.ID {
	ids := []ability.ID{u.BasicAttack()}
	for _, s := range Slots {
		if id, ok := u.Abilities[s]; ok {
			ids = append(ids, id)
		}
	}

	return ids
}

// Party is a player's party.
type Party struct {
	Units []Unit `json:"units"`
}

// Unit returns the unit in the given slot, or nil if the slot is empty.
func (p *Party) Unit(slot int) *Unit {
	for i := range p.Units {
		if p.Units[i].Slot == slot {
			return &p.Units[i]
		}
	}

	return nil
}

// AbilityTakenBy returns the slot of the unit, other than the one in
// exceptSlot, that holds ability id, or 0 if no such unit exists.
func (p *Party) AbilityTakenBy(id ability.ID, exceptSlot int) int {
	for _, u := range p.Units {
		if u.Slot == exceptSlot {
			continue
		}
		for _, taken := range u.Abilities {
			if taken == id {
				return u.Slot
			}
		}
	}

	return 0
}
