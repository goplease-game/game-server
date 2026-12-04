package party

import (
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
)

// MaxSnapshotBytes caps the JSON size of a MatchSnapshot a match report may
// carry: a full party with every ability spelled out stays well below it.
const MaxSnapshotBytes = 64 << 10

// MatchSnapshot is a party as it was fielded in a match. It is kept with the
// match for good, so it spells out every ability and status in full: later
// edits to the roster or to the game's abilities do not change it.
type MatchSnapshot struct {
	Units []MatchUnit `json:"units"`
	// Statuses defines every status the units' abilities apply.
	Statuses map[status.Type]status.Status `json:"statuses"`
}

// MatchUnit is a unit as it entered a match, plus whether it lived to the end.
type MatchUnit struct {
	Slot        int         `json:"slot"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Portrait    string      `json:"portrait"`
	AttackType  AttackType  `json:"attack_type"`
	AttackStyle AttackStyle `json:"attack_style"`
	HP          int         `json:"hp"`
	ATK         int         `json:"atk"`
	MP          int         `json:"mp"`
	// Abilities are the basic attack first, then the rest in slot order.
	Abilities []ability.Ability `json:"abilities"`
	// Survived is false for a unit that died; a unit never placed survived.
	Survived bool `json:"survived"`
}

// AttackOf returns the attack type and style a basic attack stands for.
// ok is false when id is not a basic attack.
func AttackOf(id ability.ID) (t AttackType, s AttackStyle, ok bool) {
	switch id {
	case ability.BasicMeleeAttack:
		return Melee, Physical, true
	case ability.BasicRangeAttack:
		return Ranged, Physical, true
	case ability.BasicMagicAttack:
		return Ranged, Magic, true
	default:
		return "", "", false
	}
}
