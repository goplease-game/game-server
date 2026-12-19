package arena_test

import (
	"encoding/json"
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/api"
	"github.com/goplease-game/game-server/ds"
)

// A player can't end the opponent's turn: they get an error, and the turn
// goes on as it was instead of starting over, in the game log too.
func TestEndTurnOfOpponentIsRefused(t *testing.T) {
	for _, tc := range []struct {
		name string
		// unitID is the unit the request names, given the acting one.
		unitID func(acting ds.ID) ds.ID
	}{
		{name: "naming the acting unit", unitID: func(acting ds.ID) ds.ID { return acting }},
		{name: "naming no unit", unitID: func(ds.ID) ds.ID { return ds.NilID }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ar, p1, p2 := setupGame(t)
			placeUnit(t, ar, p1.ID, BasID, -3, 0)
			july := placeUnit(t, ar, p2.ID, JulyID, 0, 1)
			ar.Phase = game.PlayPhase
			ar.DisableTurnTimer = true
			activate(ar, july)
			s := game.NewSessionFromSnapshot(ar)

			data, err := json.Marshal(game.EndTurnPayload{UnitID: tc.unitID(july.ID)})
			if err != nil {
				t.Fatal(err)
			}
			s.Handle(p1.ID, api.EndTurnAction, data)

			if ar.ActiveUnitID != july.ID {
				t.Errorf("active unit is %s, want it to stay %s", ar.ActiveUnitID, july.ID)
			}

			var refused bool
			for _, m := range drain(s.P1Events) {
				switch m.Action {
				case api.ErrorAction:
					refused = true
				case api.GameLogAction: // the error is logged for the player
				default:
					t.Errorf("the player got %s, want only an error", m.Action)
				}
			}
			if !refused {
				t.Error("the player got no error")
			}
			for _, m := range drain(s.P2Events) {
				t.Errorf("the opponent got %s: %v, want nothing", m.Action, m.Data)
			}

			// The opponent still ends their own turn.
			s.Handle(p2.ID, api.EndTurnAction, data)
			if ar.ActiveUnitID == july.ID {
				t.Error("the opponent could not end their own turn")
			}
		})
	}
}
