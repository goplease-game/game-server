package game

import (
	"slices"

	"github.com/goplease-game/game-server/ability"
)

// Lesson is what comes of practice in a battle: an ability of a unit gone to
// another level.
type Lesson struct {
	// Ability is the ability at its new level.
	Ability ability.ID
	// Better is the skill, by the adventure's ID, to tell the player it has got
	// better; "" to tell nothing.
	Better string
}

// TakeLessons gives the units what they have learnt since it was last called,
// and returns it to be told to the players.
func (a *Arena) TakeLessons() (state ApplyStates) {
	for _, u := range a.UnitsQueue {
		for _, l := range u.lessons {
			u.setAbility(l.Ability)
			state.ToAll(ApplyState{SetAbility: new(l.Ability), Lesson: l.Better, ToUnitID: u.ID})
		}
		u.lessons = nil
	}

	return state
}

// Untold returns what the unit has learnt and the players have not been told
// of: the blow that ends a battle leaves no time for it.
func (u *Unit) Untold() []Lesson { return u.lessons }

// noteUse has the unit learn from the use of ability id, a passive that has
// done something too.
func (u *Unit) noteUse(id ability.ID) {
	if u.Learn != nil {
		u.lessons = append(u.lessons, u.Learn(id)...)
	}
}

// setAbility puts id in place of the same ability at another level, which
// goes on cooling down as it did.
func (u *Unit) setAbility(id ability.ID) {
	old := u.abilityNow(id)
	i := slices.Index(u.Abilities, old)
	if i < 0 || old == id {
		return
	}
	u.Abilities[i] = id
	cd := u.Cooldowns[old]
	delete(u.Cooldowns, old)
	u.SetCooldown(id, cd)
}

// abilityNow returns ability id at the level the unit has it now; id itself
// if it does not have it.
func (u *Unit) abilityNow(id ability.ID) ability.ID {
	for _, has := range u.Abilities {
		if has.Plain() == id.Plain() {
			return has
		}
	}

	return id
}
