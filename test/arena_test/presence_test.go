package arena_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/api"
)

func count(msgs []api.OutMessage, action api.Action) int {
	n := 0
	for _, m := range msgs {
		if m.Action == action {
			n++
		}
	}
	return n
}

// logTexts returns the texts of the game log messages among msgs.
func logTexts(t *testing.T, msgs []api.OutMessage) []string {
	t.Helper()

	var texts []string
	for _, m := range msgs {
		if m.Action != api.GameLogAction {
			continue
		}
		b, err := json.Marshal(m.Data)
		if err != nil {
			t.Fatal(err)
		}
		var entry struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(b, &entry); err != nil {
			t.Fatal(err)
		}
		texts = append(texts, entry.Text)
	}
	return texts
}

// countLogs counts the log texts that end with suffix.
func countLogs(texts []string, suffix string) int {
	n := 0
	for _, text := range texts {
		if strings.HasSuffix(text, suffix) {
			n++
		}
	}
	return n
}

// Both players are announced in the log, then the player the game waits
// for is reported idling once, and back once they do something.
func TestPresenceIsLogged(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	ar.DisableTurnTimer = true
	s := game.NewSessionFromSnapshot(ar)
	s.IdleAfter = 20 * time.Millisecond

	s.Handle(p1.ID, api.ReadyToPlay, nil)
	s.Handle(p2.ID, api.ReadyToPlay, nil)

	texts := logTexts(t, drain(s.P1Events))
	drain(s.P2Events)
	if got := countLogs(texts, " connected"); got != 2 {
		t.Errorf("log has %d connected lines, want 2: %q", got, texts)
	}

	time.Sleep(100 * time.Millisecond)
	texts = logTexts(t, drain(s.P1Events))
	drain(s.P2Events)
	if got := countLogs(texts, " is idling"); got != 1 {
		t.Fatalf("log has %d idling lines, want 1: %q", got, texts)
	}

	waited := p1
	if !strings.Contains(texts[0], p1.ID.String()) {
		waited = p2
	}

	s.Handle(waited.ID, api.ActivityAction, nil)
	s.Handle(waited.ID, api.ActivityAction, nil)
	texts = logTexts(t, drain(s.P1Events))
	if got := countLogs(texts, " is back"); got != 1 {
		t.Errorf("log has %d back lines, want 1: %q", got, texts)
	}
}

// Closing the session while the game waits for a player stops the idle
// watch: before, it fired later and sent to the closed event channel,
// which panicked. Actions after Close do nothing.
func TestCloseStopsIdleWatch(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	s := game.NewSessionFromSnapshot(ar)
	s.IdleAfter = 20 * time.Millisecond

	s.Handle(p1.ID, api.ReadyToPlay, nil)
	s.Handle(p2.ID, api.ReadyToPlay, nil)

	s.Close()
	s.Close() // twice is fine

	time.Sleep(100 * time.Millisecond)
	s.Handle(p1.ID, api.ActivityAction, nil)
	s.HandleDisconnect(p2.ID, true)

	for msg := range s.P1Events {
		_ = msg // drains what was sent before Close; ends because the channel is closed
	}
	for msg := range s.P2Events {
		_ = msg
	}
}
