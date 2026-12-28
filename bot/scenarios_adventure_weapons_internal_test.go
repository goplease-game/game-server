package bot

import (
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
)

const (
	strike = ability.BasicMeleeAttack
	shoot  = ability.BasicRangeAttack
)

// Gang Up is for a foe with a friend on the other side, whom the unit gets opposite to.
func TestGangsUpWithAFriend(t *testing.T) {
	id := ability.AtLevel(ability.AdventureGangUp, 2)
	foe := enemy(2, 0, 30, 1)
	u := testUnit(botOwner, 0, 0, 20, 2, 2, strike, id)
	b := testBot(u, foe, testUnit(botOwner, 3, 0, 10, 2, 2, strike))
	assertUsesAt(t, b.simulateUnitTurn(u), id, foe.PosVal())
	if u.PosVal() != (game.HexCoord{Q: 1}) {
		t.Errorf("it strikes from %s", u.PosVal())
	}

	u = testUnit(botOwner, 0, 0, 20, 2, 2, strike, id)
	assertUsesAt(t, testBot(u, foe).simulateUnitTurn(u), strike, foe.PosVal())
}

// What gives another action for a kill is used for one before the basic attack.
func TestEliminatesTheWeak(t *testing.T) {
	id := ability.AtLevel(ability.AdventureEliminate, 1)
	for hp, want := range map[int]ability.ID{2: id, 30: strike} {
		u, foe := testUnit(botOwner, 0, 0, 20, 5, 2, strike, id), enemy(1, 0, hp, 1)
		assertUsesAt(t, testBot(u, foe).simulateUnitTurn(u), want, foe.PosVal())
	}
}

// A hook is for a foe out of reach.
func TestHooksTheFar(t *testing.T) {
	id := ability.AtLevel(ability.AdventureGrapplingHook, 1)
	for q, want := range map[int]ability.ID{1: strike, 5: id} {
		u, foe := testUnit(botOwner, 0, 0, 20, 2, 2, strike, id), enemy(q, 0, 30, 1)
		assertUsesAt(t, testBot(u, foe).simulateUnitTurn(u), want, foe.PosVal())
	}
}

func TestHamstringsWhoComes(t *testing.T) {
	id := ability.AtLevel(ability.AdventureHamstringShot, 1)
	turn := func(foe *game.Unit) *simAction {
		foe.Abilities = []ability.ID{strike}
		u := testUnit(botOwner, 0, 0, 20, 5, 2, shoot, id)
		return testBot(u, foe).simulateUnitTurn(u)
	}
	foe := enemy(3, 0, 30, 1)
	assertUsesAt(t, turn(foe), id, foe.PosVal())
	foe = enemy(1, 0, 30, 1)
	assertUsesAt(t, turn(foe), shoot, foe.PosVal())
	foe = enemy(3, 0, 30, 1)
	foe.Statuses = map[status.Type]status.Value{status.Hamstrung: {}}
	assertUsesAt(t, turn(foe), shoot, foe.PosVal())
}

// A piercing shot is for those in a line, whom the unit finds a cell to shoot along.
func TestPiercesThoseInALine(t *testing.T) {
	id := ability.AtLevel(ability.AdventurePiercingShot, 1)
	u := testUnit(botOwner, 0, 0, 20, 4, 2, shoot, id)
	near, far := enemy(2, -1, 30, 1), enemy(3, -1, 30, 1)
	act := testBot(u, near, far).simulateUnitTurn(u)
	if act == nil || act.useAbility == nil || act.useAbility.abilityID != id || u.PosVal().R != -1 {
		t.Fatalf("from %s it does %+v", u.PosVal(), act)
	}
	u = testUnit(botOwner, 0, 0, 20, 4, 2, shoot, id)
	assertUsesAt(t, testBot(u, near).simulateUnitTurn(u), shoot, near.PosVal())
}

func TestSpinsAndBlasts(t *testing.T) {
	spin, ball := ability.AtLevel(ability.AdventureIdolihuSpin, 3), ability.AtLevel(ability.AdventureFireball, 3)
	burst := ability.AtLevel(ability.AdventureCorpseExplosion, 3)
	u := testUnit(botOwner, 0, 0, 20, 2, 2, strike, spin)
	assertUsesAt(t, testBot(u, enemy(1, 0, 30, 1), enemy(0, 1, 30, 1)).simulateUnitTurn(u), spin, u.PosVal())

	u = testUnit(botOwner, 0, 0, 20, 4, 2, shoot, ball)
	act := testBot(u, enemy(3, 0, 30, 1), enemy(3, -1, 30, 1)).simulateUnitTurn(u)
	if act == nil || act.useAbility == nil || act.useAbility.abilityID != ball {
		t.Fatalf("it does %+v", act)
	}
	// Not where a friend would burn to death.
	u = testUnit(botOwner, 0, 0, 20, 4, 2, shoot, ball)
	friend := testUnit(botOwner, 3, -1, 1, 1, 2, strike)
	foe := enemy(3, 0, 5, 1)
	assertUsesAt(t, testBot(u, foe, friend).simulateUnitTurn(u), shoot, foe.PosVal())

	u = testUnit(botOwner, 0, 0, 20, 2, 2, shoot, burst)
	corpse := enemy(2, 0, 10, 1)
	corpse.IsDead, corpse.CurrentHP = true, 0
	assertUsesAt(t, testBot(u, corpse, enemy(3, 0, 30, 1), enemy(2, 1, 30, 1)).simulateUnitTurn(u), burst, corpse.PosVal())
}

// Who cannot walk hits those beside it, and does not try to get to the rest.
func TestHamstrungStaysWhereItIs(t *testing.T) {
	for q, hits := range map[int]bool{1: true, 2: false} {
		u, foe := testUnit(botOwner, 0, 0, 20, 2, 2, strike), enemy(q, 0, 30, 1)
		u.Statuses = map[status.Type]status.Value{status.Hamstrung: {}}
		act := testBot(u, foe).simulateUnitTurn(u)
		if (act != nil) != hits || act != nil && act.moveUnit != nil {
			t.Errorf("with a foe %d cells away it does %+v", q, act)
		}
	}
}
