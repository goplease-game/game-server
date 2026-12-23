package game

import (
	"time"

	"github.com/goplease-game/game-server/api"
)

// EscapeTurns is how many turns each unit has to have, in a battle of the
// adventure, with neither side seeing the other, for the first player to have
// got away.
const EscapeTurns = 2

// joinBattle brings in the units that join a battle of the adventure now,
// each on the cell it stands on, last in the queue: see Arena.Joining.
func (s *Session) joinBattle() {
	ar := s.Arena
	if ar.Joining == nil {
		return
	}
	for _, u := range ar.Joining() {
		at := u.PosVal()
		// Nobody could go to the cell while the unit stood there out of the battle.
		if ar.Board.Cells[at] == nil {
			ar.Board.Cells[at] = &BoardCell{Coord: at}
		}
		ar.Board.Cells[at].Unit = u
		ar.UnitsQueue = append(ar.UnitsQueue, u)
		s.unitCache[u.ID] = u
		s.broadcast(api.OutMessage{
			Action: api.UnitPlacedAction,
			Data:   PlaceUnitPayload{Coord: at, Unit: u},
		})
		s.Log.LogSystem(`%s joins the battle`, unitTag(u))
	}
}

// watchSight notes whether the two sides of a battle of the adventure see
// each other now, see Arena.InSight.
func (s *Session) watchSight() {
	if s.Arena.InSight != nil && s.Arena.InSight() {
		s.Arena.unseenTurns = 0
	}
}

// checkEscape counts the turn just over as one with neither side seeing the
// other, if so it is, and ends the battle once there have been enough of them
// in a row. It reports whether the battle is over.
func (s *Session) checkEscape() bool {
	ar := s.Arena
	if ar.InSight == nil {
		return false
	}
	ar.unseenTurns++
	s.watchSight()
	if ar.unseenTurns < EscapeTurns*len(ar.UnitsQueue) {
		return false
	}

	ar.FinalizeStats(time.Now())
	s.Log.LogSystem("The party got away")
	s.broadcast(api.OutMessage{Action: api.EscapedAction, Data: ar.Stats})
	ar.Phase = GameOverPhase
	s.cancelTimer(ar.ID)
	if s.OnGameOver != nil {
		s.OnGameOver(Result{WinnerIndex: -1, Reason: EndReasonEscape})
	}

	return true
}
