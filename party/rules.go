package party

import (
	"fmt"
	"unicode/utf8"

	"github.com/goplease-game/game-server/ability"
)

// Problem is one reason a unit or a party is not ready for battle.
type Problem struct {
	// Slot is the unit's slot, or 0 for a problem of the whole party.
	Slot int `json:"slot,omitempty"`
	// Field names the unit field at fault, such as "hp" or
	// "abilities.passive". Empty for a problem of the whole party or unit.
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// String formats the problem for logs and error messages.
func (p Problem) String() string {
	switch {
	case p.Slot == 0:
		return p.Message
	case p.Field == "":
		return fmt.Sprintf("unit %d: %s", p.Slot, p.Message)
	default:
		return fmt.Sprintf("unit %d: %s %s", p.Slot, p.Field, p.Message)
	}
}

// CheckUnit returns what is wrong with the unit's own data: text, portrait,
// stats and the abilities in its slots. Empty ability slots are not a
// problem here, see Party.Problems. Call Unit.Sanitize first.
func CheckUnit(u *Unit) []Problem {
	var pp []Problem
	add := func(field, msg string, args ...any) {
		pp = append(pp, Problem{Slot: u.Slot, Field: field, Message: fmt.Sprintf(msg, args...)})
	}

	if u.Slot < 1 || u.Slot > Size {
		add("slot", "must be from 1 to %d", Size)
	}

	switch n := utf8.RuneCountInString(u.Name); {
	case n == 0:
		add("name", "is required")
	case n > MaxNameLen:
		add("name", "must be at most %d characters", MaxNameLen)
	}

	if utf8.RuneCountInString(u.Description) > MaxDescriptionLen {
		add("description", "must be at most %d characters", MaxDescriptionLen)
	}

	if !ValidPortrait(u.Portrait) {
		add("portrait", "must be lowercase letters, digits, - or _")
	}

	if !u.AttackType.Valid() {
		add("attack_type", "must be %q or %q", Melee, Ranged)
	}

	if !u.AttackStyle.Valid() {
		add("attack_style", "must be %q or %q", Physical, Magic)
	}

	pp = append(pp, checkStats(u)...)
	pp = append(pp, checkAbilities(u)...)

	return pp
}

func checkStats(u *Unit) []Problem {
	var pp []Problem
	add := func(field, msg string, args ...any) {
		pp = append(pp, Problem{Slot: u.Slot, Field: field, Message: fmt.Sprintf(msg, args...)})
	}

	switch {
	case u.HP < MinHP:
		add("hp", "must be at least %d", MinHP)
	case u.HP%HPStep != 0:
		add("hp", "must be a multiple of %d", HPStep)
	}

	if u.ATK < MinATK {
		add("atk", "must be at least %d", MinATK)
	}

	if u.MP < MinMP || u.MP > MaxMP {
		add("mp", "must be from %d to %d", MinMP, MaxMP)
	}

	// The balance means nothing until every stat is in its bounds.
	if len(pp) == 0 && u.AttackType.Valid() {
		switch w := u.Weight(); {
		case w > 0:
			add("", "stats cost %d weight point(s) more than the unit has", w)
		case w < 0:
			add("", "stats leave %d weight point(s) unspent", -w)
		}
	}

	return pp
}

func checkAbilities(u *Unit) []Problem {
	var pp []Problem

	seen := make(map[ability.ID]Slot, len(u.Abilities))
	for _, s := range Slots {
		id, ok := u.Abilities[s]
		if !ok {
			continue
		}

		field := "abilities." + string(s)
		add := func(msg string, args ...any) {
			pp = append(pp, Problem{Slot: u.Slot, Field: field, Message: fmt.Sprintf(msg, args...)})
		}

		if !ability.Exists(id) {
			add("ability %q does not exist", id)
			continue
		}

		ab := ability.ByID(id)

		if ab.Kind() != s.Kind() {
			add("takes a %s ability, %q is %s", s.Kind(), id, ab.Kind())
			continue
		}

		if req := ab.Requirement(); req != ability.AttackAny && string(req) != string(u.AttackType) {
			add("ability %q is for %s units only", id, req)
		}

		if other, dup := seen[id]; dup {
			add("ability %q is already in slot %s", id, other)
		}
		seen[id] = s
	}

	for s := range u.Abilities {
		if !s.Valid() {
			pp = append(pp, Problem{Slot: u.Slot, Field: "abilities", Message: fmt.Sprintf("slot %q is unknown", s)})
		}
	}

	return pp
}

// Problems returns every reason the party is not ready for battle: what
// CheckUnit finds in each unit, empty unit and ability slots, and abilities
// taken by more than one unit. A party with no problems is valid.
func (p *Party) Problems() []Problem {
	var pp []Problem

	bySlot := make(map[int]*Unit, len(p.Units))
	for i := range p.Units {
		u := &p.Units[i]
		if _, dup := bySlot[u.Slot]; dup {
			pp = append(pp, Problem{Message: fmt.Sprintf("slot %d holds more than one unit", u.Slot)})
			continue
		}
		bySlot[u.Slot] = u
	}

	owner := make(map[ability.ID]int)
	for slot := 1; slot <= Size; slot++ {
		u, ok := bySlot[slot]
		if !ok {
			pp = append(pp, Problem{Message: fmt.Sprintf("slot %d is empty", slot)})
			continue
		}

		pp = append(pp, CheckUnit(u)...)

		for _, s := range Slots {
			id, ok := u.Abilities[s]
			if !ok {
				pp = append(pp, Problem{Slot: slot, Field: "abilities." + string(s), Message: "is empty"})
				continue
			}

			if first, taken := owner[id]; taken {
				pp = append(pp, Problem{
					Slot:    slot,
					Field:   "abilities." + string(s),
					Message: fmt.Sprintf("ability %q is already taken by unit %d", id, first),
				})
				continue
			}
			owner[id] = slot
		}
	}

	for slot := range bySlot {
		if slot < 1 || slot > Size {
			pp = append(pp, Problem{Message: fmt.Sprintf("slot %d is out of range", slot)})
		}
	}

	return pp
}

// Valid reports whether the party is ready for battle.
func (p *Party) Valid() bool {
	return len(p.Problems()) == 0
}
