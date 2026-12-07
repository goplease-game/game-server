package arena_test

import (
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
)

func TestBasicAttack(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	u1 := placeUnit(t, ar, p1.ID, BasID, 0, 0)
	u2 := placeUnit(t, ar, p2.ID, JulyID, 0, 1)

	ar.ActiveUnitID = u1.ID
	ar.ActivePlayer = 0

	expectedHP := u2.CurrentHP - u1.CurrentAtk
	states := useAbilityAt(t, ar, p1.ID, ability.BasicMeleeAttack, u2.PosVal())

	if u2.CurrentHP != expectedHP {
		t.Errorf("expected hp %d, got %d", expectedHP, u2.CurrentHP)
	}

	assertStateContains(t, states.Global, stateCases{
		"hp_reduced": func(s game.ApplyState) bool {
			return s.ToUnitID == u2.ID && s.SetHP != nil && *s.SetHP == expectedHP
		},
	})
}

func TestBonusAttackFromHunterMark(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	u1 := placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	u2 := placeUnit(t, ar, p2.ID, JulyID, 0, 3)

	ar.ActiveUnitID = u2.ID
	ar.ActivePlayer = 1

	u1.CurrentHP = 3
	game.ApplyStatusToUnit(ar, status.Marked, u2, u1)
	// +1 from Marked should kill u1 and must give +1 to u2 permanently
	u2.CurrentAtk = 2

	expectedDmg := 3
	expectedNewAtk := 3

	states := useAbilityAt(t, ar, p2.ID, ability.BasicMagicAttack, u1.PosVal())

	assertStateContains(t, states.Global, stateCases{
		"hp_changed": func(s game.ApplyState) bool {
			return s.ToUnitID == u1.ID && s.ChangeHP != nil && *s.ChangeHP == -expectedDmg
		},
		"hp_reduced_to_0": func(s game.ApplyState) bool {
			return s.ToUnitID == u1.ID && s.SetHP != nil && *s.SetHP == 0
		},
		"dead": func(s game.ApplyState) bool {
			return s.ToUnitID == u1.ID && s.IsDead
		},
		"attack_increased": func(s game.ApplyState) bool {
			return s.ToUnitID == u2.ID && s.SetAtk != nil && *s.SetAtk == expectedNewAtk
		},
	})
}

// A Shadow Step aimed off the board or at an occupied cell must be refused,
// not crash the server. The bot once picked a cell next to a target on the
// board's edge that lay off the board.
func TestShadowStepRejectsBadCell(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	silver := placeUnit(t, ar, p1.ID, SilverID, 2, 2) // on the edge
	enemy := placeUnit(t, ar, p2.ID, JulyID, 1, 2)
	ar.ActiveUnitID = silver.ID
	ar.ActivePlayer = 0

	offBoard := game.HexCoord{Q: 3, R: 2}
	if ar.Board.CellExists(offBoard) {
		t.Fatalf("test setup: %v should be off the board", offBoard)
	}

	for name, at := range map[string]game.HexCoord{
		"off the board": offBoard,
		"occupied":      enemy.PosVal(),
	} {
		_, err := ar.UseAbility(game.UseAbilityPayload{AbilityID: ability.ShadowStep, Target: &at}, p1.ID)
		if err == nil {
			t.Errorf("%s: Shadow Step to %v succeeded, want an error", name, at)
		}
		if silver.PosVal() != (game.HexCoord{Q: 2, R: 2}) {
			t.Fatalf("%s: Silver moved to %v", name, silver.PosVal())
		}
	}

	// A free cell on the board still works.
	useAbilityAt(t, ar, p1.ID, ability.ShadowStep, game.HexCoord{Q: 1, R: 1})
	if silver.PosVal() != (game.HexCoord{Q: 1, R: 1}) {
		t.Errorf("Silver at %v after Shadow Step, want 1:1", silver.PosVal())
	}
}
