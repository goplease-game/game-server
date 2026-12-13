package game

import (
	"testing"

	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/party"
)

// Template IDs of the default party.
const (
	logTestBasID  = 1
	logTestGritID = 2
	logTestMistID = 5
	logTestJulyID = 6
)

// logTest is an arena with a session that logs what happens on it.
type logTest struct {
	t      *testing.T
	ar     *Arena
	s      *Session
	p1, p2 *Player
}

func newLogTest(t *testing.T) *logTest {
	t.Helper()

	p1 := NewPlayer(ds.NewID(), "Player 1", 0, StartingUnits(ds.NewID(), party.Default()))
	p2 := NewPlayer(ds.NewID(), "Player 2", 1, StartingUnits(ds.NewID(), party.Default()))
	ar := NewArena(p1, p2)
	ar.ActivePlayer = 0

	return &logTest{t: t, ar: ar, s: NewSessionFromSnapshot(ar), p1: p1, p2: p2}
}

// put places a unit of p's party on the cell at, whoever's turn to place it is.
func (lt *logTest) put(p *Player, templateID int, at HexCoord) *Unit {
	lt.t.Helper()

	_, idx := lt.ar.PlayerByID(p.ID)
	lt.ar.Players[0].UnitsPlacedThisRound = idx
	lt.ar.Players[1].UnitsPlacedThisRound = 0

	cell := lt.ar.Board.Cells[at]
	cell.IsSafeZone = true
	cell.SafeZonePlayer = idx
	lt.ar.Board.Cells[at] = cell

	u, err := lt.ar.PlaceUnitFromHandToBoard(templateID, at, p.ID)
	if err != nil {
		lt.t.Fatalf("place unit: %v", err)
	}
	u.OwnerID = p.ID
	lt.s.unitCache[u.ID] = u

	return u
}

// use runs the handler of ability id cast by u on the cell at and logs its states.
func (lt *logTest) use(u *Unit, id ability.ID, at HexCoord) {
	lt.t.Helper()

	states, err := abilityHandlers[id](lt.ar, abilityUsedEvent{By: u, Ab: ability.ByID(id), At: at})
	if err != nil {
		lt.t.Fatalf("use %s: %v", id, err)
	}
	lt.s.logStates(states)
}

// wantLine fails unless the log has the line want, tags stripped.
func (lt *logTest) wantLine(want string) {
	lt.t.Helper()

	for _, m := range lt.s.Log.All() {
		if StripTags(m.Text) == want {
			return
		}
	}
	lt.t.Errorf("the log has no %q", want)
}

// Temporal Anchor puts the unit back where it started its turn. The log says
// so, or the unit looks to stand where it last moved.
func TestTemporalAnchorReturnIsLogged(t *testing.T) {
	lt := newLogTest(t)
	grit := lt.put(lt.p1, logTestGritID, HexCoord{Q: 0, R: 0})
	start := grit.PosVal()

	ApplyStatusToUnit(lt.ar, status.TemporalAnchor, grit, grit)
	OnTurnStart(lt.ar, grit)

	moved := HexCoord{Q: 1, R: -1}
	lt.ar.Board.Cells[start].Unit = nil
	grit.Pos = &moved
	lt.ar.Board.Cells[moved].Unit = grit

	lt.ar.ActiveUnitID = grit.ID
	states, err := lt.ar.EndTurn(lt.p1.ID)
	if err != nil {
		t.Fatalf("end turn: %v", err)
	}
	lt.s.logStates(states)

	if grit.PosVal() != start {
		t.Fatalf("Temporal Anchor left the unit at %s, want %s", grit.PosVal(), start)
	}
	lt.wantLine("Grit returned to 0:0")
}

func TestPowerPushIsLogged(t *testing.T) {
	lt := newLogTest(t)
	grit := lt.put(lt.p1, logTestGritID, HexCoord{Q: 0, R: 0})
	july := lt.put(lt.p2, logTestJulyID, HexCoord{Q: 0, R: 1})
	start := july.PosVal()

	lt.use(grit, ability.PowerPush, start)

	if july.PosVal() == start {
		t.Fatalf("test setup: Power Push did not move the target")
	}
	lt.wantLine("July was pushed to " + july.PosVal().String())
}

func TestGrapplingHookIsLogged(t *testing.T) {
	lt := newLogTest(t)
	grit := lt.put(lt.p1, logTestGritID, HexCoord{Q: 0, R: 0})
	bas := lt.put(lt.p2, logTestBasID, HexCoord{Q: 0, R: 3})
	start := bas.PosVal()

	lt.use(grit, ability.GrapplingHook, start)

	if bas.PosVal() == start {
		t.Fatalf("test setup: Grappling Hook did not move the target")
	}
	lt.wantLine("Bas was pulled to " + bas.PosVal().String())
}

func TestTranslocationIsLogged(t *testing.T) {
	lt := newLogTest(t)
	mist := lt.put(lt.p1, logTestMistID, HexCoord{Q: 0, R: 0})
	july := lt.put(lt.p2, logTestJulyID, HexCoord{Q: 0, R: 2})

	lt.use(mist, ability.Translocation, july.PosVal())

	lt.wantLine("Mist swapped to 0:2")
	lt.wantLine("July swapped to 0:0")
}
