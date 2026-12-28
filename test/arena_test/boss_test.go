package arena_test

import (
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
)

func TestBloodthirstHealsByWhatTheHitTook(t *testing.T) {
	hit := func(shield int) int {
		ar, p1, p2 := setupGame(t)
		boss := placeUnit(t, ar, p1.ID, SilverID, 0, 0)
		foe := placeUnit(t, ar, p2.ID, JulyID, 0, 1)
		boss.Abilities = []ability.ID{ability.AdventureBloodthirst}
		boss.BaseHP, boss.CurrentHP = 40, 10
		foe.BaseHP, foe.CurrentHP, foe.CurrentShield = 6, 6, shield
		ar.DealDamageToUnit(boss, foe, 9)

		return boss.CurrentHP
	}
	if hp := hit(0); hp != 13 { // no more than it had
		t.Errorf("it has %d HP, want 13", hp)
	}
	if hp := hit(9); hp != 10 {
		t.Errorf("a shield fed it: %d HP", hp)
	}
}

func TestDevourEatsACorpse(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	boss := placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	foe := placeUnit(t, ar, p2.ID, JulyID, 0, 2)
	placeUnit(t, ar, p1.ID, GritID, 0, 3)
	placeUnit(t, ar, p2.ID, FletchID, 3, 0).Abilities = nil // no shots of its own
	boss.Abilities = []ability.ID{ability.AdventureDevour}
	boss.BaseHP, boss.CurrentHP = 40, 10
	foe.Abilities = nil // nothing of its own on its death
	atk := boss.CurrentAtk

	game.OnTurnStart(ar, boss)
	if boss.CurrentHP != 10 || boss.CurrentAtk != atk {
		t.Fatal("it has eaten the living")
	}
	makeCorpse(t, ar, boss, foe)
	game.OnTurnStart(ar, boss)
	if boss.CurrentHP != 16 || boss.CurrentAtk != atk+1 || ar.UnitAt(foe.PosVal()) != nil {
		t.Errorf("it has %d HP and %d ATK, the corpse is %v", boss.CurrentHP, boss.CurrentAtk, ar.UnitAt(foe.PosVal()))
	}
}

func TestRaiseDeadBringsAnAllyBack(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	boss := placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	foe := placeUnit(t, ar, p2.ID, JulyID, 0, 1)
	fallen := placeUnit(t, ar, p1.ID, GritID, 0, 2)
	other := placeUnit(t, ar, p2.ID, FletchID, 0, 3)
	boss.Abilities = []ability.ID{ability.AdventureRaiseDead}
	fallen.CurrentAtk += 3
	game.ApplyStatusToUnit(ar, status.Stunned, foe, fallen)
	makeCorpse(t, ar, boss, foe) // nearer, but no friend
	makeCorpse(t, ar, other, fallen)
	queue := len(ar.UnitsQueue)

	game.OnTurnStart(ar, boss)
	if fallen.IsDead || !foe.IsDead || fallen.CurrentHP != fallen.BaseHP/2 || fallen.CurrentAtk != fallen.BaseAtk || len(fallen.Statuses) > 0 {
		t.Errorf("the fallen is %+v", fallen)
	}
	if len(ar.UnitsQueue) != queue+1 || ar.UnitsQueue[queue] != fallen {
		t.Error("the fallen has no turn")
	}
	makeCorpse(t, ar, other, fallen)
	game.OnTurnStart(ar, boss)
	if !fallen.IsDead {
		t.Error("it raises one every turn")
	}
}
