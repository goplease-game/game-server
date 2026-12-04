package report_test

import (
	"testing"
	"time"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/party"
	"github.com/goplease-game/game-server/report"
)

func TestReportCarriesPartySnapshot(t *testing.T) {
	p1ID, p2ID := ds.NewID(), ds.NewID()
	p1 := game.NewPlayer(p1ID, "Player 1", 0, game.StartingUnits(p1ID, party.Default()))
	p2 := game.NewPlayer(p2ID, "Player 2", 1, game.StartingUnits(p2ID, party.Default()))
	a := game.NewArena(p1, p2)

	// Things that happen during the match must not reach the snapshot,
	// except who died.
	bas := p1.Units[0]
	bas.IsDead = true
	bas.BaseMP++ // e.g. Haste
	bas.Name = "renamed"

	a.FinalizeStats(time.Now())
	r := report.NewMatchReport(a, game.Result{WinnerIndex: 1, Reason: game.EndReasonNormal})

	snap := r.Players[0].Party
	if snap == nil || len(snap.Units) != party.Size {
		t.Fatalf("party snapshot = %+v, want %d units", snap, party.Size)
	}

	want := party.Default().Units[0]
	got := snap.Units[0]
	if got.Name != want.Name || got.MP != want.MP || got.HP != want.HP || got.ATK != want.ATK {
		t.Errorf("unit 1 = %s HP %d ATK %d MP %d, want it as it entered the match", got.Name, got.HP, got.ATK, got.MP)
	}
	if got.AttackType != want.AttackType || got.AttackStyle != want.AttackStyle {
		t.Errorf("attack = %s/%s, want %s/%s", got.AttackType, got.AttackStyle, want.AttackType, want.AttackStyle)
	}
	if got.Survived {
		t.Error("a dead unit is marked as survived")
	}
	if !snap.Units[1].Survived {
		t.Error("a living unit is not marked as survived")
	}

	if len(got.Abilities) == 0 || got.Abilities[0].ID != ability.BasicMeleeAttack || got.Abilities[0].Name == "" {
		t.Errorf("abilities = %+v, want the basic attack first, in full", got.Abilities)
	}
	if st, ok := snap.Statuses[status.Provoked]; !ok || st.Description == "" {
		t.Error("statuses are not snapshotted in full")
	}

	if r.Players[1].Party == nil || !r.Players[1].Party.Units[0].Survived {
		t.Error("the other side's party is missing or wrong")
	}
}

// A prepared arena, like a client scenario, is not built by NewArena: its
// session snapshots the parties, placed units included.
func TestSessionSnapshotsPreparedArena(t *testing.T) {
	p1ID, p2ID := ds.NewID(), ds.NewID()
	p1 := game.NewPlayer(p1ID, "Player 1", 0, game.StartingUnits(p1ID, party.Default()))
	p2 := game.NewPlayer(p2ID, "Player 2", 1, game.StartingUnits(p2ID, party.Default()))

	board := game.NewBoard()
	placed := p1.Units[0]
	p1.Units = p1.Units[1:]
	at := game.HexCoord{Q: 0, R: 0}
	placed.Pos = &at
	board.Cells[at].Unit = placed

	a := &game.Arena{ID: ds.NewID(), Players: [2]*game.Player{p1, p2}, Board: board, UnitsQueue: []*game.Unit{placed}}
	game.NewSessionFromSnapshot(a)

	snap := a.Stats.Parties[p1ID]
	if snap == nil || len(snap.Units) != party.Size {
		t.Fatalf("party snapshot = %+v, want all %d heroes", snap, party.Size)
	}
	if snap.Units[0].Slot != 1 || snap.Units[0].Name != placed.Name {
		t.Errorf("first hero = slot %d %q, want the placed slot 1 %q", snap.Units[0].Slot, snap.Units[0].Name, placed.Name)
	}

	placed.IsDead = true
	a.FinalizeStats(time.Now())
	if snap.Units[0].Survived || !snap.Units[1].Survived {
		t.Error("survivors are not tracked for a prepared arena")
	}
}
