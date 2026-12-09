package game

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"time"

	"github.com/goplease-game/game-server/api"
	"github.com/goplease-game/game-server/ds"
)

// DefaultReconnectGrace is how long a player who dropped the connection
// has to rejoin before the match ends in the opponent's favour.
const DefaultReconnectGrace = 60 * time.Second

// ErrMatchOver is returned when a player tries to rejoin a match that has
// already ended.
var ErrMatchOver = errors.New("the match is over")

// RejoinToken returns the secret key the player at index uses to rejoin
// the match after the connection drops.
func (s *Session) RejoinToken(index int) string {
	return s.rejoinTokens[index]
}

// HandleDisconnect is called when playerID drops the connection, whether
// they closed the game (quit) or the connection broke. The match goes on:
// the player has ReconnectGrace to rejoin, and loses when they do not.
func (s *Session) HandleDisconnect(playerID ds.ID, quit bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed || s.Arena.Phase == GameOverPhase || s.away[playerID] != nil {
		return
	}

	p, idx := s.Arena.PlayerByID(playerID)
	if p == nil {
		return
	}

	what := "lost connection"
	if quit {
		what = "quit"
	}

	if s.ReconnectGrace <= 0 {
		s.Log.LogSystem(`%s %s`, playerTag(p), what)
		s.flushGameLog()
		s.endByDisconnect(idx)
		return
	}

	s.Log.LogSystem(`%s %s. Waiting %ds for them to come back`,
		playerTag(p), what, int(s.ReconnectGrace/time.Second))
	s.flushGameLog()

	var t *time.Timer
	t = time.AfterFunc(s.ReconnectGrace, func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		if s.closed || s.Arena.Phase == GameOverPhase || s.away[playerID] != t {
			return // back in time, or the match ended some other way
		}
		delete(s.away, playerID)

		s.Log.LogSystem(`%s did not come back`, playerTag(p))
		s.flushGameLog()
		s.endByDisconnect(idx)
	})
	s.away[playerID] = t
}

// Rejoin puts playerID back into the match on a new connection: it sends
// them the match as it stands, and once their client is ready (ready to
// play), whose turn it is. ErrMatchOver when the match has ended.
func (s *Session) Rejoin(playerID ds.ID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed || s.Arena.Phase == GameOverPhase {
		return ErrMatchOver
	}

	p, idx := s.Arena.PlayerByID(playerID)
	if p == nil {
		return ErrMatchOver
	}

	s.send(playerID, api.OutMessage{Action: api.NewGameAction, Data: s.newGamePayload(idx)})
	if s.started {
		// The log so far goes out once the client is ready for it.
		s.catchingUp[playerID] = true
	}

	if t := s.away[playerID]; t != nil {
		t.Stop()
		delete(s.away, playerID)
		s.Log.LogSystem(`%s is back`, playerTag(p))
		s.flushGameLog()
	}

	return nil
}

// Abandon ends the match with playerID losing, for a player who dropped the
// connection and chose not to come back.
func (s *Session) Abandon(playerID ds.ID) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed || s.Arena.Phase == GameOverPhase {
		return
	}

	if t := s.away[playerID]; t != nil {
		t.Stop()
		delete(s.away, playerID)
	}

	s.handleSurrender(playerID)
	s.flushGameLog()
}

// resendTurn tells a player who rejoined whose turn it is, as the game
// loop told them when the turn began.
func (s *Session) resendTurn(playerID ds.ID) {
	switch s.Arena.Phase {
	case PlacementPhase:
		actor := s.Arena.Players[s.Arena.PlacementActorIndex()]
		if actor.ID == playerID {
			s.send(playerID, api.OutMessage{Action: api.PlaceUnitAction})
			return
		}

	case PlayPhase:
		u := s.Arena.ActingUnit()
		if u == nil {
			break
		}
		s.send(playerID, api.OutMessage{
			Action: api.ActiveUnitChangedAction,
			Data:   ActiveUnitChangedPayload{UnitID: u.ID},
		})
		if owner, _ := s.Arena.PlayerByUnitID(u.ID); owner != nil && owner.ID == playerID {
			s.send(playerID, api.OutMessage{
				Action: api.PlayUnitAction,
				Data:   PlayUnitPayload{UnitID: u.ID},
			})
			return
		}

	case GameOverPhase:
		return
	}

	s.send(playerID, api.OutMessage{Action: api.WaitingForOpponent})
}

// endByDisconnect ends the match because the player at loserIdx left it.
func (s *Session) endByDisconnect(loserIdx int) {
	loser := s.Arena.Players[loserIdx]

	s.Arena.Phase = GameOverPhase
	s.cancelTimer(s.Arena.ID)
	s.stopIdleWatch()
	s.stopAwayTimers()
	s.Arena.FinalizeStats(time.Now())

	s.sendToOpponent(loser.ID, api.OutMessage{Action: api.OppDisconnectedAction, Data: s.Arena.Stats})

	if s.OnGameOver != nil {
		s.OnGameOver(Result{WinnerIndex: 1 - loserIdx, Reason: EndReasonDisconnect})
	}
}

// stopAwayTimers stops waiting for the players who dropped the connection.
func (s *Session) stopAwayTimers() {
	for id, t := range s.away {
		t.Stop()
		delete(s.away, id)
	}
}

// newRejoinToken returns a fresh secret key for rejoining a match.
func newRejoinToken() string {
	b := make([]byte, 24) // 192 bits: not guessable
	_, _ = rand.Read(b)   // never fails, see crypto/rand.Read
	return base64.RawURLEncoding.EncodeToString(b)
}

// sendLogHistory sends a player who rejoined the game log so far, which
// was held back while their client got ready.
func (s *Session) sendLogHistory(playerID ds.ID) {
	if !s.catchingUp[playerID] {
		return
	}
	delete(s.catchingUp, playerID)

	// Messages still waiting in Out are not history: the next flush sends them.
	all := s.Log.All()
	history := all[:len(all)-len(s.Log.Out)]
	for _, msg := range history {
		if seesLogMessage(msg, playerID) {
			s.send(playerID, api.OutMessage{Action: api.GameLogAction, Data: msg})
		}
	}
}

// seesLogMessage tells whether playerID is shown msg: a message for
// everyone, or one for them alone.
func seesLogMessage(msg Message, playerID ds.ID) bool {
	return msg.Recipient == ds.NilID || msg.Recipient == playerID
}
