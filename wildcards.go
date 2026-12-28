package game

import (
	"errors"

	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
	"github.com/goplease-game/game-server/ds"
)

// The abilities no hero of the default party has: Venom Blade, Haste,
// Disrupt and the passives Executioner, Bodyguard and Steady Aim.

var (
	// ErrAlreadyHasted indicates that Haste targets a unit that has it already.
	ErrAlreadyHasted = errors.New("the unit is already hasted")

	// ErrDisrupted indicates that a disrupted unit tries an ability other than its basic attack.
	ErrDisrupted = errors.New("disrupted: only the basic attack can be used")
)

// metaPoisoner is the Poisoned status meta key holding the poisoner's ID.
const metaPoisoner = "poisoner"

// validateHasteTarget refuses Haste on a unit that has it already: it does
// not stack.
func validateHasteTarget(target *Unit) error {
	if target != nil && target.HasStatus(status.Hasted) {
		return abilityErr(ability.Haste, ErrAlreadyHasted)
	}

	return nil
}

// poisonedSH deals the poison's strength as damage at the start of the
// unit's turn, past its shield. The strength is the status duration, so the
// usual end-of-turn countdown weakens the poison by 1 and removes it at 0.
// A new poison keeps the stronger of the two.
var poisonedSH = &statusHandler{
	mutate: func(_ *Arena, v *status.Value, from, to *Unit) {
		v.Duration += max(from.CurrentAtk, 1) - 1 // a poison's own is 1
		v.Meta = map[string]any{metaPoisoner: from.ID}

		if old, ok := to.Statuses[status.Poisoned]; ok && old.Duration >= v.Duration {
			v.Duration = old.Duration
			v.Meta = old.Meta
		}
	},
	onTurnStart: func(a *Arena, u *Unit, v status.Value) (state ApplyStates) {
		var poisoner *Unit
		if id, ok := v.Meta[metaPoisoner].(ds.ID); ok {
			poisoner = a.unitByID(id) // nil once it is dead
		}

		state.ToAll(ApplyState{ShowText: new("Poison!"), ToUnitID: u.ID})
		state.With(a.takeHP(poisoner, u, v.Duration))

		// Hunter's Mark rewards the poisoner for the kill.
		if mark, ok := u.Statuses[status.Marked]; ok && !u.Alive() && poisoner != nil {
			state.With(markedSH.onDamageReceived(a, poisoner, u, mark))
		}

		return state
	},
}

// hastedSH adds its value to the unit's move points, both the base and the
// current ones, and takes it back on removal (e.g. by Purge).
var hastedSH = &statusHandler{
	onApply: func(_ *Arena, _, to *Unit, sv status.Value) (state ApplyStates) {
		to.BaseMP += sv.Value
		to.CurrentMP += sv.Value
		state.ToAll(
			ApplyState{SetBaseMP: new(to.BaseMP), ToUnitID: to.ID},
			ApplyState{ChangeMP: new(sv.Value), ToUnitID: to.ID},
			ApplyState{SetMP: new(to.CurrentMP), ToUnitID: to.ID},
		)

		return
	},
	onRemove: func(_ *Arena, u *Unit, sv status.Value) (state ApplyStates) {
		u.BaseMP -= sv.Value
		u.CurrentMP = max(u.CurrentMP-sv.Value, 0)
		state.ToAll(
			ApplyState{SetBaseMP: new(u.BaseMP), ToUnitID: u.ID},
			ApplyState{SetMP: new(u.CurrentMP), ToUnitID: u.ID},
		)

		return
	},
}

// disruptedSH leaves the unit only its basic attack.
var disruptedSH = &statusHandler{
	validateAbilityTarget: func(_ *Arena, _ *Unit, ab ability.Ability, _ *HexCoord, _ status.Value) error {
		if ab.IsBasicAttack() {
			return nil
		}

		return abilityErr(ab.ID, ErrDisrupted)
	},
}

// executionerBonus is the extra damage source deals to target with
// Executioner: a hit on an enemy at half HP or lower.
func executionerBonus(source, target *Unit, val int) int {
	if source == nil || val <= 0 || !source.IsEnemy(target) {
		return 0
	}
	if target.CurrentHP*2 > target.BaseHP {
		return 0
	}

	ab, ok := source.Passive(ability.Executioner)
	if !ok {
		return 0
	}
	source.noteUse(ab.ID)

	return ab.Effect.BonusDamage
}

// steadyAimBonus is the extra damage of u's basic attack with Steady Aim:
// when u has not moved this turn.
func steadyAimBonus(u *Unit) int {
	if u.movedThisTurn {
		return 0
	}

	ab, ok := u.Passive(ability.SteadyAim)
	if !ok {
		return 0
	}
	u.noteUse(ab.ID)

	return ab.Effect.BonusDamage
}

// useBodyguardAbility is called as the unit ends its turn. It reports whether
// an ally with Bodyguard stands next to the unit then, so its shield does not
// decay: what counts is where the unit ends the turn, not where it started.
func useBodyguardAbility(a *Arena, unit *Unit) (st ApplyStates, guarded bool) {
	if unit.CurrentShield < 1 {
		return
	}

	for _, u := range a.AlliesReachingWith(unit, ability.Bodyguard) {
		ab, _ := u.Passive(ability.Bodyguard)
		id := ab.ID
		if u.ID == unit.ID { // a bodyguard does not guard itself
			continue
		}
		if !u.CanReact() {
			continue
		}

		u.noteUse(id)
		st.ToAll(ApplyState{UseAbility: new(UseAbilityPayload{
			UnitID:    u.ID,
			AbilityID: id,
			Target:    unit.Pos,
		}), ToUnitID: unit.ID})

		return st, true // trigger only once
	}

	return
}
