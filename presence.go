package game

import (
	"time"

	"github.com/goplease-game/game-server/ds"
)

// DefaultIdleAfter is how long the player the game waits for may do nothing
// before the game log says they are idling.
const DefaultIdleAfter = 15 * time.Second

// waitFor records that the game now waits for playerID to move, and starts
// counting how long the player does nothing. Matches without a second
// player (scenarios) are not watched. Call with s.mu held.
func (s *Session) waitFor(playerID ds.ID) {
	if s.Arena.DisableBot || s.IdleAfter <= 0 {
		return
	}

	s.waitingOn = playerID
	s.restartIdleWatch()
}

// noteActivity records that playerID did something: the game log says the
// player is back if it said they were idling. Call with s.mu held.
func (s *Session) noteActivity(playerID ds.ID) {
	if s.Arena.Phase == GameOverPhase {
		return
	}

	if s.idle[playerID] {
		s.idle[playerID] = false
		if p, _ := s.Arena.PlayerByID(playerID); p != nil {
			s.Log.LogSystem(`%s is back`, playerTag(p))
		}
	}

	if playerID == s.waitingOn {
		s.restartIdleWatch()
	}
}

// restartIdleWatch starts counting IdleAfter again for s.waitingOn.
func (s *Session) restartIdleWatch() {
	s.stopIdleWatch()

	playerID := s.waitingOn
	s.idleTimer = time.AfterFunc(s.IdleAfter, func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		// A player who dropped the connection is already reported as gone.
		if s.closed || s.Arena.Phase == GameOverPhase || s.away[playerID] != nil || s.waitingOn != playerID || s.idle[playerID] {
			return
		}
		p, _ := s.Arena.PlayerByID(playerID)
		if p == nil {
			return
		}

		s.idle[playerID] = true
		s.Log.LogSystem(`%s is idling`, playerTag(p))
		s.flushGameLog()
	})
}

// stopIdleWatch stops counting how long s.waitingOn does nothing.
func (s *Session) stopIdleWatch() {
	if s.idleTimer != nil {
		s.idleTimer.Stop()
		s.idleTimer = nil
	}
}
