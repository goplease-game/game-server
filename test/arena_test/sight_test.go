package arena_test

import (
	"encoding/json"
	"errors"
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
)

// An ability is not aimed through a wall, whatever its range.
func TestNoAimingThroughWalls(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	archer := placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	foe := placeUnit(t, ar, p2.ID, JulyID, 2, 0)
	archer.Abilities = append(archer.Abilities, ability.AdventureHuntersMark)
	ar.Phase = game.PlayPhase
	activate(ar, archer)
	mark, at := ability.ByID(ability.AdventureHuntersMark), foe.PosVal()

	if err := ar.ValidateAbilityUse(archer, mark, &at); err != nil {
		t.Fatalf("in the open: %v", err)
	}
	wall := game.HexCoord{Q: 1}
	delete(ar.Board.Cells, wall)
	if err := ar.ValidateAbilityUse(archer, mark, &at); err != nil {
		t.Fatalf("over a hole: %v", err)
	}
	ar.Board.Walls = game.Walls{wall: true}
	if err := ar.ValidateAbilityUse(archer, mark, &at); !errors.Is(err, game.ErrTargetOutOfSight) {
		t.Fatalf("through a wall: %v, want %v", err, game.ErrTargetOutOfSight)
	}
}

func TestClearSight(t *testing.T) {
	// 0:0 and 1:1 are two steps apart, with 1:0 and 0:1 side by side between.
	from, to := game.HexCoord{}, game.HexCoord{Q: 1, R: 1}
	left, right := game.HexCoord{Q: 1}, game.HexCoord{R: 1}
	for name, c := range map[string]struct {
		walls game.Walls
		clear bool
	}{
		"no walls":     {nil, true},
		"one side":     {game.Walls{left: true}, true},
		"other side":   {game.Walls{right: true}, true},
		"both sides":   {game.Walls{left: true, right: true}, false},
		"at the ends":  {game.Walls{from: true, to: true}, true},
		"out of a way": {game.Walls{{Q: -1}: true}, true},
	} {
		if c.walls.ClearSight(from, to) != c.clear || c.walls.ClearSight(to, from) != c.clear {
			t.Errorf("%s: clear is not %v both ways", name, c.clear)
		}
	}
}

func TestWallsGoOverJSON(t *testing.T) {
	data, err := json.Marshal(&game.Board{Walls: game.Walls{{Q: 1, R: -2}: true, {Q: 3}: true}}) //nolint:errchkjson // the board has its own marshalling
	if err != nil {
		t.Fatal(err)
	}
	var b game.Board
	err = json.Unmarshal(data, &b)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Walls) != 2 || !b.Walls[game.HexCoord{Q: 1, R: -2}] || !b.Walls[game.HexCoord{Q: 3}] {
		t.Fatalf("walls came back as %v", b.Walls)
	}
}
