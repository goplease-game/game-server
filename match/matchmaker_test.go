package match_test

import (
	"errors"
	"testing"
	"time"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/match"
)

// profiles maps player connections to signed-in users for the test.
type profiles map[ds.ID]match.Profile

func (p profiles) lookup(playerID ds.ID) (match.Profile, bool) {
	prof, ok := p[playerID]
	return prof, ok
}

func noop(*game.Arena, int) {}

func paired(t *testing.T) (match.Callback, <-chan *game.Arena) {
	t.Helper()

	ch := make(chan *game.Arena, 2)
	return func(a *game.Arena, _ int) { ch <- a }, ch
}

func TestEnqueueUsesProfiles(t *testing.T) {
	alice := match.Profile{UserID: ds.NewID(), Username: "alice"}
	p1, p2 := ds.NewID(), ds.NewID()

	mm := match.New(noop, profiles{p1: alice}.lookup)
	cb, arenas := paired(t)

	mm.Enqueue(p1, false, cb)
	mm.Enqueue(p2, false, cb)

	select {
	case a := <-arenas:
		if a.Players[0].UserID != alice.UserID || a.Players[0].Name != "alice" {
			t.Errorf("signed-in player = %+v", a.Players[0])
		}
		if !a.Players[1].UserID.IsNil() || a.Players[1].Name == "" {
			t.Errorf("guest player = %+v", a.Players[1])
		}
		if a.Friendly {
			t.Error("matchmaking game must not be friendly")
		}
	case <-time.After(time.Second):
		t.Fatal("players were not paired")
	}
}

func TestEnqueueDoesNotPairUserWithThemselves(t *testing.T) {
	alice := match.Profile{UserID: ds.NewID(), Username: "alice"}
	conn1, conn2, guest := ds.NewID(), ds.NewID(), ds.NewID()

	mm := match.New(noop, profiles{conn1: alice, conn2: alice}.lookup)
	cb, arenas := paired(t)

	mm.Enqueue(conn1, false, cb)
	mm.Enqueue(conn2, false, cb)

	select {
	case <-arenas:
		t.Fatal("a user was paired with themselves")
	case <-time.After(100 * time.Millisecond):
	}

	// The next player takes the longest-waiting connection.
	mm.Enqueue(guest, false, cb)

	select {
	case a := <-arenas:
		if a.Players[0].ID != conn1 || a.Players[1].ID != guest {
			t.Errorf("paired %s vs %s, want %s vs %s", a.Players[0].ID, a.Players[1].ID, conn1, guest)
		}
	case <-time.After(time.Second):
		t.Fatal("players were not paired")
	}
}

func TestJoinOwnFriendRoom(t *testing.T) {
	alice := match.Profile{UserID: ds.NewID(), Username: "alice"}
	conn1, conn2, friend := ds.NewID(), ds.NewID(), ds.NewID()

	mm := match.New(noop, profiles{conn1: alice, conn2: alice}.lookup)
	cb, arenas := paired(t)

	code := mm.CreateFriendRoom(conn1, cb)

	if err := mm.JoinFriendRoom(code, conn2, cb); !errors.Is(err, match.ErrSameUser) {
		t.Fatalf("err = %v, want ErrSameUser", err)
	}

	// The room stays open for someone else.
	if err := mm.JoinFriendRoom(code, friend, cb); err != nil {
		t.Fatalf("JoinFriendRoom: %v", err)
	}

	select {
	case a := <-arenas:
		if !a.Friendly {
			t.Error("friend room game must be friendly")
		}
	case <-time.After(time.Second):
		t.Fatal("friend game did not start")
	}
}
