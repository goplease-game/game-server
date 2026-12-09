package arena_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/api"
)

// startedSession returns a session whose players are both ready: the
// match runs, in placement with player 1 to place.
func startedSession(t *testing.T) (*game.Session, *game.Player) {
	t.Helper()

	ar, p1, p2 := setupGame(t)
	ar.DisableTurnTimer = true
	s := game.NewSessionFromSnapshot(ar)
	s.IdleAfter = 0

	s.Handle(p1.ID, api.ReadyToPlay, nil)
	s.Handle(p2.ID, api.ReadyToPlay, nil)
	drain(s.P1Events)
	drain(s.P2Events)

	return s, p1
}

// gameOver collects the result a session reports from any goroutine.
func gameOver(s *game.Session) <-chan game.Result {
	results := make(chan game.Result, 1)
	s.OnGameOver = func(r game.Result) { results <- r }
	return results
}

// A player who disconnects has ReconnectGrace to come back; the opponent
// is told in the log, and wins when the player does not come back.
func TestDisconnectEndsMatchAfterGrace(t *testing.T) {
	for _, tc := range []struct {
		quit bool
		want string
	}{
		{quit: true, want: " quit. Waiting 0s for them to come back"},
		{quit: false, want: " lost connection. Waiting 0s for them to come back"},
	} {
		s, p1 := startedSession(t)
		s.ReconnectGrace = 30 * time.Millisecond
		results := gameOver(s)

		s.HandleDisconnect(p1.ID, tc.quit)
		s.HandleDisconnect(p1.ID, tc.quit) // reported twice: logged once

		msgs := drain(s.P2Events)
		if got := countLogs(logTexts(t, msgs), tc.want); got != 1 {
			t.Errorf("log has %d %q lines, want 1: %q", got, tc.want, logTexts(t, msgs))
		}
		if got := count(msgs, api.OppDisconnectedAction); got != 0 {
			t.Errorf("opponent got opp_disconnected before the grace ended")
		}

		select {
		case res := <-results:
			if res.WinnerIndex != 1 || res.Reason != game.EndReasonDisconnect {
				t.Errorf("result = %+v, want player 2 winning by disconnect", res)
			}
		case <-time.After(time.Second):
			t.Fatal("the match did not end after the grace")
		}

		msgs = drain(s.P2Events)
		if got := count(msgs, api.OppDisconnectedAction); got != 1 {
			t.Errorf("opponent got %d opp_disconnected, want 1", got)
		}
		if got := countLogs(logTexts(t, msgs), " did not come back"); got != 1 {
			t.Errorf("log has %d did-not-come-back lines, want 1", got)
		}
		if s.Arena.Phase != game.GameOverPhase {
			t.Errorf("phase = %v, want game over", s.Arena.Phase)
		}
	}
}

// With no grace the match ends as soon as the player disconnects.
func TestDisconnectWithoutGraceEndsMatch(t *testing.T) {
	s, p1 := startedSession(t)
	s.ReconnectGrace = 0
	results := gameOver(s)

	s.HandleDisconnect(p1.ID, false)

	if count(drain(s.P2Events), api.OppDisconnectedAction) != 1 {
		t.Error("opponent was not told the player left")
	}
	select {
	case res := <-results:
		if res.WinnerIndex != 1 {
			t.Errorf("winner = %d, want 1", res.WinnerIndex)
		}
	default:
		t.Fatal("the match did not end")
	}
}

// A player who rejoins in time gets the match as it stands with their own
// rejoin token, is told it is their turn to place once ready, and the match
// does not end when the grace would have run out.
func TestRejoinDuringPlacement(t *testing.T) {
	s, p1 := startedSession(t)
	s.ReconnectGrace = 30 * time.Millisecond
	results := gameOver(s)

	s.HandleDisconnect(p1.ID, false)
	drain(s.P1Events) // the log line about leaving, which nobody reads
	drain(s.P2Events)

	if err := s.Rejoin(p1.ID); err != nil {
		t.Fatalf("Rejoin: %v", err)
	}

	msgs := drain(s.P1Events)
	if len(msgs) == 0 || msgs[0].Action != api.NewGameAction {
		t.Fatalf("rejoined player got %v first, want new_game", msgs)
	}
	payload, ok := msgs[0].Data.(game.NewGamePayload)
	if !ok {
		t.Fatalf("new_game data is %T", msgs[0].Data)
	}
	if payload.RejoinToken != s.RejoinToken(0) || payload.RejoinToken == "" {
		t.Errorf("rejoin token = %q, want the player's own", payload.RejoinToken)
	}
	if payload.Phase != game.PlacementPhase {
		t.Errorf("phase = %v, want placement", payload.Phase)
	}
	if got := count(msgs, api.GameLogAction); got != 0 {
		t.Errorf("rejoined player got %d log lines before their client was ready", got)
	}
	if got := countLogs(logTexts(t, drain(s.P2Events)), " is back"); got != 1 {
		t.Errorf("opponent's log has %d is-back lines, want 1", got)
	}

	// Ready on the new connection: the whole log so far, in order, then
	// told to place; the game is not restarted.
	s.Handle(p1.ID, api.ReadyToPlay, nil)
	msgs = drain(s.P1Events)
	if count(msgs, api.PlaceUnitAction) != 1 {
		t.Errorf("rejoined player got %v, want place_unit", actions(msgs))
	}
	logs := logTexts(t, msgs)
	started, back := indexOfLog(logs, "Game started."), indexOfLog(logs, " is back")
	if started < 0 || back < started || countLogs(logs, " is back") != 1 {
		t.Errorf("rejoined player's log = %q, want it all once, Game started before is back", logs)
	}
	if last := msgs[len(msgs)-1].Action; last == api.GameLogAction {
		t.Errorf("rejoined player got the log after the turn: %v", actions(msgs))
	}

	// Ready again (a client that resends it): the log is not sent twice.
	s.Handle(p1.ID, api.ReadyToPlay, nil)
	if got := count(drain(s.P1Events), api.GameLogAction); got != 0 {
		t.Errorf("a second ready sent %d log lines again", got)
	}
	if countLogs(logTexts(t, drain(s.P2Events)), "Game started.") != 0 {
		t.Error("the game was started again")
	}

	time.Sleep(100 * time.Millisecond)
	select {
	case res := <-results:
		t.Fatalf("match ended after the player came back: %+v", res)
	default:
	}
}

// A player who rejoins during the play phase is told whose turn it is: to
// play when the active unit is theirs, to wait otherwise.
func TestRejoinDuringPlay(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	placeUnit(t, ar, p1.ID, 1, -2, 2)
	u2 := placeUnit(t, ar, p2.ID, 1, 2, -2)
	ar.Phase = game.PlayPhase
	ar.ActiveUnitID = u2.ID
	ar.DisableTurnTimer = true

	s := game.NewSessionFromSnapshot(ar)
	s.IdleAfter = 0
	s.Handle(p1.ID, api.ReadyToPlay, nil)
	s.Handle(p2.ID, api.ReadyToPlay, nil)
	drain(s.P1Events)
	drain(s.P2Events)

	for _, tc := range []struct {
		player *game.Player
		events chan api.OutMessage
		want   api.Action
	}{
		{player: p1, events: s.P1Events, want: api.WaitingForOpponent},
		{player: p2, events: s.P2Events, want: api.PlayUnitAction},
	} {
		drain(s.P1Events)
		drain(s.P2Events)

		s.HandleDisconnect(tc.player.ID, false)
		drain(tc.events)
		if err := s.Rejoin(tc.player.ID); err != nil {
			t.Fatalf("Rejoin: %v", err)
		}

		msgs := drain(tc.events)
		payload, _ := msgs[0].Data.(game.NewGamePayload)
		if payload.ActiveUnitID != u2.ID {
			t.Errorf("%s: active unit = %v, want %v", tc.player.Name, payload.ActiveUnitID, u2.ID)
		}

		s.Handle(tc.player.ID, api.ReadyToPlay, nil)
		msgs = drain(tc.events)
		if count(msgs, api.ActiveUnitChangedAction) != 1 || count(msgs, tc.want) != 1 {
			t.Errorf("%s got %v, want active_unit_changed and %s", tc.player.Name, actions(msgs), tc.want)
		}
	}
}

// Choosing not to come back ends the match with the player losing.
func TestAbandonLoses(t *testing.T) {
	s, p1 := startedSession(t)
	results := gameOver(s)

	s.HandleDisconnect(p1.ID, true)
	drain(s.P2Events)
	s.Abandon(p1.ID)

	if count(drain(s.P1Events), api.YouLoseAction) != 1 {
		t.Error("the player who abandoned did not get you_lose")
	}
	if count(drain(s.P2Events), api.OppSurrenderedAction) != 1 {
		t.Error("the opponent was not told")
	}
	select {
	case res := <-results:
		if res.WinnerIndex != 1 || res.Reason != game.EndReasonSurrender {
			t.Errorf("result = %+v, want player 2 winning by surrender", res)
		}
	default:
		t.Fatal("the match did not end")
	}

	if err := s.Rejoin(p1.ID); !errors.Is(err, game.ErrMatchOver) {
		t.Errorf("Rejoin after the match = %v, want ErrMatchOver", err)
	}
}

// The players' rejoin tokens are secret and differ.
func TestRejoinTokens(t *testing.T) {
	s, _ := startedSession(t)

	a, b := s.RejoinToken(0), s.RejoinToken(1)
	if len(a) < 32 || len(b) < 32 || a == b {
		t.Errorf("tokens %q and %q: want two different long ones", a, b)
	}
}

func actions(msgs []api.OutMessage) []api.Action {
	out := make([]api.Action, len(msgs))
	for i, m := range msgs {
		out[i] = m.Action
	}
	return out
}

// indexOfLog returns the index of the first log text ending in suffix, or -1.
func indexOfLog(texts []string, suffix string) int {
	for i, text := range texts {
		if strings.HasSuffix(text, suffix) {
			return i
		}
	}
	return -1
}
