package report_test

import (
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/report"
)

func TestNewMatchReportEndless(t *testing.T) {
	a := newArena()
	a.Players[0].UserID = ds.NewID()
	a.EnableEndless()
	a.CurrentRound = 3 // two rounds survived

	r := report.NewMatchReport(a, game.Result{WinnerIndex: 1, Reason: game.EndReasonNormal})

	if r.Mode != report.ModeEndless || r.Ranked {
		t.Errorf("mode %q, ranked %v; want an unranked endless run", r.Mode, r.Ranked)
	}
	want := 2 * game.EndlessScorePerRound
	if p := r.Players[0]; p.PlayerType != report.PlayerTypeUser || p.Score != want || p.Won {
		t.Errorf("heroes' player: %+v, want a user scoring %d", p, want)
	}
	if p := r.Players[1]; p.PlayerType != report.PlayerTypeBot || p.Score != 0 {
		t.Errorf("enemies' bot: %+v, want no score", p)
	}
}

func TestNewMatchReportVersus(t *testing.T) {
	if r := report.NewMatchReport(newArena(), game.Result{}); r.Mode != report.ModeVersus {
		t.Errorf("mode %q, want %q", r.Mode, report.ModeVersus)
	}
}
