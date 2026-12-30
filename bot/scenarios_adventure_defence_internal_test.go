package bot

import (
	"testing"

	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
)

// A party in no danger hits, however often its defence is ready.
func TestPartyInNoDangerHits(t *testing.T) {
	for _, c := range []struct {
		name string
		id   ability.ID
	}{
		{"Fortify", ability.AdventureFortify},
		{"Provoke", ability.AdventureProvoke},
		{"Battle Cry", ability.AdventureBattleCry},
		{"Heal", ability.AdventureHeal},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := testUnit(botOwner, 0, 0, 60, 20, 3, ability.BasicMeleeAttack, ability.AtLevel(c.id, 8))
			friend := testUnit(botOwner, 0, 1, 46, 15, 2, ability.BasicMeleeAttack)
			u.CurrentHP, u.CurrentShield, friend.CurrentShield = 58, 100, 34
			foe := enemy(1, 0, 38, 8)
			assertUsesAt(t, testBot(u, friend, foe).simulateUnitTurn(u), ability.BasicMeleeAttack, foe.PosVal())
		})
	}
}

// Provoke is for an ally in danger next to a foe who is not provoked yet.
func TestProvokeCoversAnAllyInDanger(t *testing.T) {
	id := ability.AtLevel(ability.AdventureProvoke, 3)
	u := testUnit(botOwner, 0, 0, 60, 5, 3, ability.BasicMeleeAttack, id)
	friend := testUnit(botOwner, 0, 1, 15, 5, 2, ability.BasicMeleeAttack)
	foe := enemy(1, 0, 60, 8)
	assertUsesAt(t, testBot(u, friend, foe).simulateUnitTurn(u), id, u.PosVal())

	foe.Statuses = map[status.Type]status.Value{status.Provoked: {}}
	assertUsesAt(t, testBot(u, friend, foe).simulateUnitTurn(u), ability.BasicMeleeAttack, foe.PosVal())
}

// Whoever has Focus Field hits too: they do not walk round an ally for it.
func TestFocusFieldDoesNotCostTheHit(t *testing.T) {
	for name, field := range map[string]ability.ID{
		"arena": ability.FocusField, "adventure": ability.AtLevel(ability.AdventureFocusField, 3),
	} {
		t.Run(name, func(t *testing.T) {
			foe := enemy(2, 0, 38, 8)
			u := testUnit(botOwner, 0, 0, 40, 5, 2, ability.BasicMagicAttack, field)
			beside := testUnit(botOwner, 0, 1, 40, 5, 2, ability.BasicMeleeAttack)
			assertUsesAt(t, testBot(u, beside, foe).simulateUnitTurn(u), ability.BasicMagicAttack, foe.PosVal())

			u = testUnit(botOwner, -1, 0, 40, 5, 2, ability.BasicMagicAttack, field)
			away := testUnit(botOwner, 1, 1, 40, 5, 2, ability.BasicMeleeAttack)
			act := testBot(u, away, foe).simulateUnitTurn(u)
			assertUsesAt(t, act, ability.BasicMagicAttack, foe.PosVal())
		})
	}
}
