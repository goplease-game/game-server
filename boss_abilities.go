package game

import (
	"cmp"
	"slices"

	"github.com/goplease-game/game-server/ability"
)

// The passives of the last foes of the adventure's dungeon.

// useBloodthirstAbility has u, if it has Bloodthirst, restore half of the HP its hit has taken.
func useBloodthirstAbility(a *Arena, u *Unit, taken int) (st ApplyStates) {
	if u == nil || !u.Alive() || taken <= 0 || u.CurrentHP >= u.BaseHP {
		return
	}
	ab, ok := u.Passive(ability.AdventureBloodthirst)
	if !ok {
		return
	}

	u.noteUse(ab.ID)
	st.ToAll(usedPassive(u, u, ab.ID))
	st.With(healUnit(a, u, (taken+1)/2+ab.Effect.HealHP)) //nolint:mnd // half, rounded up

	return
}

// useDevourAbility has u, if it has Devour, eat the nearest corpse at the start of its turn.
func useDevourAbility(a *Arena, u *Unit) (st ApplyStates) {
	ab, ok := u.Passive(ability.AdventureDevour)
	if !ok || !u.CanReact() {
		return
	}
	corpse := a.nearestCorpse(u, ab.AreaRadius, func(*Unit) bool { return true })
	if corpse == nil {
		return
	}

	u.noteUse(ab.ID)
	st.ToAll(usedPassive(u, u, ab.ID))
	st.With(a.removeCorpse(corpse))
	u.CurrentAtk += ab.Effect.AddAtk
	st.ToAll(
		ApplyState{ChangeAtk: new(ab.Effect.AddAtk), ToUnitID: u.ID},
		ApplyState{SetAtk: new(u.CurrentAtk), ToUnitID: u.ID},
	)
	st.With(healUnit(a, u, ab.Effect.HealHP))

	return
}

// useRaiseDeadAbility has u, if it has Raise Dead, bring an ally back at the start of its turn.
func useRaiseDeadAbility(a *Arena, u *Unit) (st ApplyStates) {
	ab, ok := u.Passive(ability.AdventureRaiseDead)
	if !ok || !u.CanReact() || !u.AbilityReady(ab.ID) {
		return
	}
	corpse := a.nearestCorpse(u, ab.AreaRadius, u.IsAlly)
	if corpse == nil {
		return
	}

	u.SetCooldown(ab.ID, ab.Cooldown)
	u.noteUse(ab.ID)
	st.ToAll(usedPassive(u, corpse, ab.ID))
	st.With(a.raise(corpse))

	return
}

// usedPassive tells that u has used its passive id on target.
func usedPassive(u, target *Unit, id ability.ID) ApplyState {
	return ApplyState{UseAbility: new(UseAbilityPayload{UnitID: u.ID, AbilityID: id, Target: target.Pos}), ToUnitID: u.ID}
}

// nearestCorpse returns the corpse nearest u within radius that may be; nil if there is none.
func (a *Arena) nearestCorpse(u *Unit, radius int, may func(*Unit) bool) *Unit {
	corpses := slices.DeleteFunc(a.Corpses(u.PosVal(), radius), func(c *Unit) bool { return !may(c) })
	if len(corpses) == 0 {
		return nil
	}

	// Of those as near, always the same one.
	return slices.MinFunc(corpses, func(x, y *Unit) int {
		at, xAt, yAt := u.PosVal(), x.PosVal(), y.PosVal()
		return cmp.Or(at.Distance(xAt)-at.Distance(yAt), xAt.R-yAt.R, xAt.Q-yAt.Q)
	})
}

// raise has corpse live again where it lies: with half of its HP and nothing left of what it
// had on, last in the queue.
func (a *Arena) raise(corpse *Unit) (st ApplyStates) {
	corpse.IsDead = false
	corpse.CurrentHP = max(1, corpse.BaseHP/2) //nolint:mnd // half
	corpse.CurrentShield = 0
	corpse.CurrentAtk = corpse.BaseAtk
	corpse.CurrentAP, corpse.CurrentMP = corpse.BaseAP, corpse.BaseMP
	corpse.Statuses, corpse.Cooldowns = nil, nil
	a.UnitsQueue = append(a.UnitsQueue, corpse)
	st.ToAll(ApplyState{Raised: true, SetHP: new(corpse.CurrentHP), SetAtk: new(corpse.CurrentAtk), ToUnitID: corpse.ID})
	st.With(a.RecalculatePhantomAP())

	return
}
