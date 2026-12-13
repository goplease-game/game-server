package arena_test

import (
	"encoding/json"
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability/status"
	"github.com/goplease-game/game-server/api"
)

// The owner gets the turn-start states as the session sends them: Global
// first, then Self. The last move points it sees must be Hamstrung's 0, not
// the turn's reset to base.
func TestHamstrungUnitStartsTurnWithNoMP(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	shoo := put(t, ar, p1.ID, GritID, 0, 0)
	fletch := put(t, ar, p2.ID, BasID, 0, 3)
	game.ApplyStatusToUnit(ar, status.Hamstrung, fletch, shoo)
	activate(ar, shoo)

	states := game.OnTurnStart(ar, shoo)

	if shoo.CurrentMP != 0 {
		t.Fatalf("server MP = %d, want 0", shoo.CurrentMP)
	}

	lastMP := -1
	for _, st := range append(states.Global, states.Self...) {
		if st.ToUnitID == shoo.ID && st.SetMP != nil {
			lastMP = *st.SetMP
		}
	}
	if lastMP != 0 {
		t.Errorf("owner ends up with MP %d, want 0", lastMP)
	}
}

// A refused move tells the player where its unit really stands and how many
// move points it has, before the error: the client has moved it already.
func TestRefusedMoveSendsUnitBack(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := put(t, ar, p1.ID, GritID, 0, 0)
	put(t, ar, p2.ID, BasID, 0, 3)
	ar.Phase = game.PlayPhase
	ar.DisableTurnTimer = true
	activate(ar, grit)
	grit.CurrentMP = 0

	s := game.NewSessionFromSnapshot(ar)

	data, err := json.Marshal(game.UnitMovedPayload{UnitID: grit.ID, Coord: game.HexCoord{Q: 1, R: 0}})
	if err != nil {
		t.Fatal(err)
	}
	s.Handle(p1.ID, api.UnitMovedAction, data)

	var gotBack, gotErr bool
	for _, m := range drain(s.P1Events) {
		switch m.Action {
		case api.ApplyStateAction:
			for _, st := range m.Data.([]game.ApplyState) {
				if st.ToUnitID != grit.ID || st.MoveTo == nil {
					continue
				}
				if *st.MoveTo != grit.PosVal() {
					t.Errorf("sent back to %v, want %v", *st.MoveTo, grit.PosVal())
				}
				if st.SetMP == nil || *st.SetMP != 0 {
					t.Errorf("sent back with MP %v, want 0", st.SetMP)
				}
				if gotErr {
					t.Error("the unit is sent back after the error")
				}
				gotBack = true
			}
		case api.ErrorAction:
			gotErr = true
		}
	}

	if !gotErr {
		t.Error("the move is not refused")
	}
	if !gotBack {
		t.Error("the unit is not sent back")
	}
	if grit.PosVal() != (game.HexCoord{Q: 0, R: 0}) {
		t.Errorf("the unit moved to %v on the server", grit.PosVal())
	}
}
