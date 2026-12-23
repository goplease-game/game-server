package bot

import (
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
)

// wallOff puts walls on the board of b in place of cells.
func wallOff(b *Bot, cells ...game.HexCoord) {
	b.state.board.Walls = game.Walls{}
	for _, c := range cells {
		delete(b.state.board.Cells, c)
		b.state.board.Walls[c] = true
	}
}

// A ranged unit does not shoot through a wall: it walks to where it sees
// its target, or, when that is too far, on the way there.
func TestArcherGoesRoundTheWall(t *testing.T) {
	wall := []game.HexCoord{{Q: 1, R: -2}, {Q: 1, R: -1}, {Q: 0, R: 0}, {Q: 0, R: 1}, {Q: -1, R: 2}, {Q: -1, R: 3}}
	from, to := game.HexCoord{Q: -1}, game.HexCoord{Q: 1}

	u := testUnit(botOwner, from.Q, from.R, 10, 1, 7, ability.BasicRangeAttack)
	b := testBot(u, enemy(to.Q, to.R, 10, 1))
	wallOff(b, wall...)
	act := b.simulateUnitTurn(u)
	if act == nil || act.moveUnit == nil || act.useAbility == nil {
		t.Fatalf("the archer does not go round to shoot: %+v", act)
	}
	if !b.state.board.Walls.ClearSight(*act.moveUnit, to) {
		t.Fatalf("the archer shoots from %s, out of sight", act.moveUnit)
	}

	u = testUnit(botOwner, from.Q, from.R, 10, 1, 1, ability.BasicRangeAttack)
	b = testBot(u, enemy(to.Q, to.R, 10, 1))
	wallOff(b, wall...)
	before := b.distancesTo(to)(from)
	act = b.simulateUnitTurn(u)
	if act == nil || act.moveUnit == nil || act.useAbility != nil {
		t.Fatalf("the slow archer does not just walk: %+v", act)
	}
	if after := b.distancesTo(to)(*act.moveUnit); after != before-1 {
		t.Fatalf("the slow archer went from %d steps away to %d", before, after)
	}
}
