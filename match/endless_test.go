package match_test

import (
	"errors"
	"testing"
	"time"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/match"
)

func TestStartEndless(t *testing.T) {
	alice := match.Profile{UserID: ds.NewID(), Username: "alice"}
	player, botID := ds.NewID(), ds.NewID()

	botSeated := make(chan int, 1)
	mm := match.New(func(_ *game.Arena, i int) { botSeated <- i }, profiles{player: alice}.lookup)
	cb, arenas := paired(t)

	a := mm.StartEndlessWith(player, botID, cb)

	if a.Endless == nil {
		t.Fatal("the run is not endless")
	}
	if p := a.Players[0]; p.ID != player || p.UserID != alice.UserID || p.IsBot {
		t.Errorf("heroes' player = %+v, want alice", p)
	}
	if p := a.Players[1]; p.ID != botID || !p.IsBot {
		t.Errorf("enemies' player = %+v, want the bot", p)
	}
	if mm.ArenaByPlayerID(player) != a || mm.ArenaByPlayerID(botID) != a {
		t.Error("the players are not in the arena")
	}

	for name, ch := range map[string]<-chan int{"player": intOf(arenas), "bot": botSeated} {
		select {
		case <-ch:
		case <-time.After(time.Second):
			t.Fatalf("the %s was not seated", name)
		}
	}

	if err := mm.StartEndless(player, noop); !errors.Is(err, match.ErrAlreadyPlaying) {
		t.Errorf("second run while playing: %v, want ErrAlreadyPlaying", err)
	}
}

// intOf turns arenas handed out into a signal that one was.
func intOf(arenas <-chan *game.Arena) <-chan int {
	ch := make(chan int, 1)
	go func() {
		<-arenas
		ch <- 0
	}()

	return ch
}
