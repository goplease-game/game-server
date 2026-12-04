package arena_test

import (
	"errors"
	"testing"

	game "github.com/goplease-game/game-server"
)

// From (0, 0) the only 2-step walk to (2, 0) goes through (1, 0). With a
// unit there the walk goes round it and takes 3 steps.
var (
	moveFrom    = game.HexCoord{Q: 0, R: 0}
	moveBlocked = game.HexCoord{Q: 1, R: 0}
	moveTo      = game.HexCoord{Q: 2, R: 0}
)

func TestMoveRoundAUnitCostsTheWholeWalk(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := put(t, ar, p1.ID, GritID, moveFrom.Q, moveFrom.R)
	put(t, ar, p2.ID, BasID, moveBlocked.Q, moveBlocked.R)
	activate(ar, grit)
	grit.CurrentMP = 3

	if _, err := ar.MoveUnit(grit.ID, moveTo, p1.ID); err != nil {
		t.Fatalf("move round the unit: %v", err)
	}
	if grit.PosVal() != moveTo {
		t.Fatalf("unit at %v, want %v", grit.PosVal(), moveTo)
	}
	if grit.CurrentMP != 0 {
		t.Errorf("MP left = %d, want 0: the walk is 3 steps, not the straight 2", grit.CurrentMP)
	}
}

func TestMoveCannotPassThroughAUnit(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := put(t, ar, p1.ID, GritID, moveFrom.Q, moveFrom.R)
	put(t, ar, p2.ID, BasID, moveBlocked.Q, moveBlocked.R)
	activate(ar, grit)
	grit.CurrentMP = 2

	_, err := ar.MoveUnit(grit.ID, moveTo, p1.ID)
	if !errors.Is(err, game.ErrNotEnoughMovementPoints) {
		t.Fatalf("move through the unit: err = %v, want %v", err, game.ErrNotEnoughMovementPoints)
	}
	if grit.PosVal() != moveFrom || grit.CurrentMP != 2 {
		t.Errorf("unit at %v with %d MP, want it to stay at %v with 2", grit.PosVal(), grit.CurrentMP, moveFrom)
	}
}

func TestPathCost(t *testing.T) {
	board := game.NewBoard()
	cases := []struct {
		name    string
		blocked bool
		mp      int
		cost    int
		ok      bool
	}{
		{"straight", false, 2, 2, true},
		{"round a unit", true, 3, 3, true},
		{"round a unit, short of MP", true, 2, 0, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			board.Cells[moveBlocked].Unit = nil
			if c.blocked {
				board.Cells[moveBlocked].Unit = &game.Unit{}
			}

			cost, ok := game.PathCost(moveFrom, moveTo, c.mp, *board)
			if cost != c.cost || ok != c.ok {
				t.Errorf("PathCost = %d, %v; want %d, %v", cost, ok, c.cost, c.ok)
			}
		})
	}
}
