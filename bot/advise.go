package bot

import (
	"encoding/json"
	"fmt"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ds"
)

// Advice is what a bot would do with a unit: first go to Move, then use Ability at Target.
// Either may be missing; with neither its turn is over.
type Advice struct {
	Move    *game.HexCoord
	Ability ability.ID // "" for none
	Target  *game.HexCoord
}

// Advise returns what a bot would do now with unitID, whose turn it is, in the match as
// Session.Snapshot tells of it. The unit goes to no free cell that walkable, if not nil,
// keeps it off.
func Advise(snapshot json.RawMessage, unitID ds.ID, walkable func(game.HexCoord) bool) (Advice, error) {
	var ng game.NewGamePayload
	err := json.Unmarshal(snapshot, &ng)
	if err != nil {
		return Advice{}, fmt.Errorf("[bot] snapshot: %w", err)
	}
	if walkable != nil {
		for at, cell := range ng.Board.Cells {
			if cell != nil && cell.Unit == nil && !walkable(at) {
				delete(ng.Board.Cells, at)
			}
		}
	}

	b := &Bot{rng: newRand(0)}
	b.look(&ng)
	u := b.unitByID(unitID)
	if u == nil {
		return Advice{}, nil
	}
	act := b.simulateUnitTurn(u)
	if act == nil {
		return Advice{}, nil
	}
	a := Advice{Move: act.moveUnit}
	if act.useAbility != nil {
		a.Ability, a.Target = act.useAbility.abilityID, act.useAbility.target
	}

	return a, nil
}
