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

	ps := a.Stats.Players[a.Players[0].ID]
	ps.DamageDealt, ps.DamageReceived, ps.ShieldApplied, ps.HealingReceived = 40, 30, 20, 10

	r := report.NewMatchReport(a, game.Result{WinnerIndex: 1, Reason: game.EndReasonNormal})

	if r.Mode != report.ModeEndless || r.Ranked {
		t.Errorf("mode %q, ranked %v; want an unranked endless run", r.Mode, r.Ranked)
	}
	want := 2 * game.EndlessScorePerRound
	if p := r.Players[0]; p.PlayerType != report.PlayerTypeUser || p.Score != want || p.Won {
		t.Errorf("heroes' player: %+v, want a user scoring %d", p, want)
	}
	stats := report.EndlessStats{DamageDealt: 40, DamageTaken: 30, ShieldApplied: 20, HealingDone: 10}
	if got := r.Players[0].Endless; got == nil || *got != stats {
		t.Errorf("heroes' stats: %+v, want %+v", got, stats)
	}
	if p := r.Players[1]; p.PlayerType != report.PlayerTypeBot || p.Score != 0 || p.Endless != nil {
		t.Errorf("enemies' bot: %+v, want no score and no stats", p)
	}
}

func TestNewMatchReportVersus(t *testing.T) {
	r := report.NewMatchReport(newArena(), game.Result{})
	if r.Mode != report.ModeVersus {
		t.Errorf("mode %q, want %q", r.Mode, report.ModeVersus)
	}
	if r.Players[0].Endless != nil {
		t.Errorf("endless stats %+v in a versus match", r.Players[0].Endless)
	}
}
