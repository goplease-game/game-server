package ws_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/goplease-game/game-server/api"
	"github.com/gorilla/websocket"
)

type wsMsg struct {
	Action api.Action      `json:"action"`
	Data   json.RawMessage `json:"data"`
}

// wsPlayer is a test client: what the server sends arrives on msgs.
type wsPlayer struct {
	t    *testing.T
	conn *websocket.Conn
	msgs chan wsMsg
}

func dialPlayer(t *testing.T, wsURL string) *wsPlayer {
	t.Helper()

	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	p := &wsPlayer{t: t, conn: conn, msgs: make(chan wsMsg, 256)}
	go func() {
		defer close(p.msgs)
		for {
			var m wsMsg
			if conn.ReadJSON(&m) != nil {
				return
			}
			p.msgs <- m
		}
	}()

	return p
}

func (p *wsPlayer) send(action api.Action, data any) {
	p.t.Helper()

	b, err := json.Marshal(data)
	if err != nil {
		p.t.Fatal(err)
	}
	if err := p.conn.WriteJSON(api.InMessage{Action: action, Data: b}); err != nil {
		p.t.Fatalf("write %s: %v", action, err)
	}
}

// waitFor returns the first message for which match is true, failing the
// test when none comes within a few seconds.
func (p *wsPlayer) waitFor(what string, match func(wsMsg) bool) wsMsg {
	p.t.Helper()

	timeout := time.After(5 * time.Second)
	for {
		select {
		case m, ok := <-p.msgs:
			if !ok {
				p.t.Fatalf("connection closed waiting for %s", what)
			}
			if match(m) {
				return m
			}
		case <-timeout:
			p.t.Fatalf("no %s", what)
		}
	}
}

func (p *wsPlayer) waitAction(action api.Action) wsMsg {
	p.t.Helper()
	return p.waitFor(string(action), func(m wsMsg) bool { return m.Action == action })
}

func (p *wsPlayer) waitLog(suffix string) {
	p.t.Helper()
	p.waitFor("log line "+suffix, func(m wsMsg) bool { return isLog(m, suffix) })
}

func isLog(m wsMsg, contains string) bool {
	if m.Action != api.GameLogAction {
		return false
	}
	var entry struct {
		Text string `json:"text"`
	}
	return json.Unmarshal(m.Data, &entry) == nil && strings.Contains(entry.Text, contains)
}

type newGame struct {
	Phase       int    `json:"phase"`
	RejoinToken string `json:"rejoin_token"`
}

func parseNewGame(t *testing.T, m wsMsg) newGame {
	t.Helper()

	var g newGame
	if err := json.Unmarshal(m.Data, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

// startMatch connects two players, matches them and makes both ready. It
// returns them with their rejoin tokens.
func startMatch(t *testing.T, wsURL string) (alice, bob *wsPlayer, aliceToken string) {
	t.Helper()

	alice = dialPlayer(t, wsURL)
	bob = dialPlayer(t, wsURL)
	alice.send(api.NewGameAction, nil)
	bob.send(api.NewGameAction, nil)

	aliceGame := parseNewGame(t, alice.waitAction(api.NewGameAction))
	bobGame := parseNewGame(t, bob.waitAction(api.NewGameAction))
	if aliceGame.RejoinToken == "" || aliceGame.RejoinToken == bobGame.RejoinToken {
		t.Fatalf("rejoin tokens %q and %q: want two different ones", aliceGame.RejoinToken, bobGame.RejoinToken)
	}

	alice.send(api.ReadyToPlay, nil)
	bob.send(api.ReadyToPlay, nil)
	bob.waitLog("Game started.")

	return alice, bob, aliceGame.RejoinToken
}

// A player who closes the game and opens it again gets back into the match
// with their rejoin token: the opponent sees them leave and come back.
func TestRejoinAfterQuit(t *testing.T) {
	wsURL := startServer(t, nil)
	alice, bob, token := startMatch(t, wsURL)

	_ = alice.conn.WriteMessage(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	_ = alice.conn.Close()
	bob.waitLog(" quit. Waiting 60s for them to come back")

	again := dialPlayer(t, wsURL)
	again.send(api.RejoinMatchAction, map[string]any{"token": token})
	g := parseNewGame(t, again.waitAction(api.NewGameAction))
	if g.RejoinToken != token {
		t.Errorf("rejoined with token %q, want the same %q", g.RejoinToken, token)
	}
	bob.waitLog(" is back")

	again.send(api.ReadyToPlay, nil)
	again.waitFor("whose turn it is", func(m wsMsg) bool {
		return m.Action == api.PlaceUnitAction || m.Action == api.WaitingForOpponent
	})
}

// Rejoining while the old connection still looks alive (the drop is not
// noticed yet) moves the player to the new connection and closes the old
// one, without the opponent being told the player left.
func TestRejoinReplacesOldConnection(t *testing.T) {
	wsURL := startServer(t, nil)
	alice, bob, token := startMatch(t, wsURL)

	again := dialPlayer(t, wsURL)
	again.send(api.RejoinMatchAction, map[string]any{"token": token})
	again.waitAction(api.NewGameAction)

	// The old connection is closed by the server.
	timeout := time.After(5 * time.Second)
	for open := true; open; {
		select {
		case _, open = <-alice.msgs:
		case <-timeout:
			t.Fatal("the old connection was not closed")
		}
	}

	// The opponent hears nothing about the player leaving.
	deadline := time.After(300 * time.Millisecond)
	for {
		select {
		case m := <-bob.msgs:
			if isLog(m, " quit") || isLog(m, " lost connection") {
				t.Fatalf("opponent was told the player left: %s", m.Data)
			}
		case <-deadline:
			return
		}
	}
}

// Choosing not to come back loses the match.
func TestRejoinAbandon(t *testing.T) {
	wsURL := startServer(t, nil)
	alice, bob, token := startMatch(t, wsURL)
	_ = alice.conn.Close()
	bob.waitLog(" lost connection. Waiting")

	again := dialPlayer(t, wsURL)
	again.send(api.RejoinMatchAction, map[string]any{"token": token, "abandon": true})
	again.waitAction(api.YouLoseAction)
	bob.waitAction(api.OppSurrenderedAction)

	// The match is over: the token no longer works.
	late := dialPlayer(t, wsURL)
	late.send(api.RejoinMatchAction, map[string]any{"token": token})
	late.waitAction(api.RejoinFailedAction)
}

// An unknown token is refused.
func TestRejoinUnknownToken(t *testing.T) {
	wsURL := startServer(t, nil)

	p := dialPlayer(t, wsURL)
	p.send(api.RejoinMatchAction, map[string]any{"token": "nope"})
	p.waitAction(api.RejoinFailedAction)
}
