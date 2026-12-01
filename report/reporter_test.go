package report_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/report"
)

func newArena() *game.Arena {
	p1 := game.NewPlayer(ds.NewID(), "Player 1", 0, nil)
	p2 := game.NewPlayer(ds.NewID(), "Bot", 1, nil)
	p2.IsBot = true

	a := game.NewArena(p1, p2)
	a.Stats.RecordKill(1, ds.NewID(), ds.NewID(), "a", "b", p1.ID, p2.ID)
	a.Stats.Finalize(a.Stats.StartedAt.Add(5*time.Minute), 4)
	return a
}

func TestNewMatchReport(t *testing.T) {
	a := newArena()
	r := report.NewMatchReport(a, game.Result{WinnerIndex: 0, Reason: game.EndReasonSurrender})

	if r.ID != a.ID || r.EndReason != game.EndReasonSurrender || r.Rounds != 4 {
		t.Fatalf("unexpected match fields: %+v", r)
	}
	if r.Ranked {
		t.Error("guest vs bot must not be ranked")
	}
	if got := r.EndedAt.Sub(r.StartedAt); got != 5*time.Minute {
		t.Errorf("duration = %s, want 5m", got)
	}
	if len(r.Players) != 2 {
		t.Fatalf("players = %d, want 2", len(r.Players))
	}

	p1, p2 := r.Players[0], r.Players[1]
	if p1.PlayerType != report.PlayerTypeGuest || !p1.Won || p1.Score == 0 || p1.Name != "Player 1" {
		t.Errorf("unexpected winner: %+v", p1)
	}
	if p2.PlayerType != report.PlayerTypeBot || p2.Won || p2.Score != 0 {
		t.Errorf("unexpected loser: %+v", p2)
	}
}

func TestNewMatchReportRanked(t *testing.T) {
	newUserArena := func() *game.Arena {
		a := newArena()
		a.Players[0].UserID = ds.NewID()
		a.Players[1].UserID = ds.NewID()
		a.Players[1].IsBot = false
		return a
	}

	a := newUserArena()
	r := report.NewMatchReport(a, game.Result{Reason: game.EndReasonNormal})
	if !r.Ranked {
		t.Error("matchmaking game between two users must be ranked")
	}
	if r.Players[0].PlayerType != report.PlayerTypeUser || r.Players[0].UserID != a.Players[0].UserID {
		t.Errorf("unexpected user result: %+v", r.Players[0])
	}

	a = newUserArena()
	a.Friendly = true
	if report.NewMatchReport(a, game.Result{}).Ranked {
		t.Error("friend room game must not be ranked")
	}
}

func TestReporterSends(t *testing.T) {
	received := make(chan report.MatchReport, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/gs/matches/" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Errorf("Authorization = %q", got)
		}

		var m report.MatchReport
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
			t.Errorf("decode: %v", err)
		}
		received <- m
		_, _ = w.Write([]byte(`{"created":true}`))
	}))
	defer srv.Close()

	rep := report.NewReporter(srv.URL+"/", "secret")
	m := report.NewMatchReport(newArena(), game.Result{Reason: game.EndReasonNormal})
	rep.Report(m)

	select {
	case got := <-received:
		if got.ID != m.ID || len(got.Players) != 2 {
			t.Errorf("unexpected report: %+v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("report was not sent")
	}

	rep.Close(context.Background())
}

func TestReporterRetry(t *testing.T) {
	tests := []struct {
		name         string
		status       int
		wantAttempts int32
	}{
		{"retries server errors until success", http.StatusServiceUnavailable, 3},
		{"does not retry rejected reports", http.StatusUnprocessableEntity, 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if attempts.Add(1) < 3 {
					w.WriteHeader(tc.status)
					return
				}
				_, _ = w.Write([]byte(`{"created":true}`))
			}))
			defer srv.Close()

			rep := report.NewReporter(srv.URL, "secret", report.WithRetry(5, time.Millisecond, 5*time.Millisecond))
			rep.Report(report.NewMatchReport(newArena(), game.Result{Reason: game.EndReasonNormal}))

			// Close waits for the queue to drain.
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			rep.Close(ctx)

			if got := attempts.Load(); got != tc.wantAttempts {
				t.Errorf("attempts = %d, want %d", got, tc.wantAttempts)
			}
		})
	}
}

func TestReporterDisabled(_ *testing.T) {
	rep := report.NewReporter("", "")
	rep.Report(report.NewMatchReport(newArena(), game.Result{}))
	rep.Close(context.Background())
}

func TestReporterReportAfterClose(_ *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()

	rep := report.NewReporter(srv.URL, "secret")
	rep.Close(context.Background())
	rep.Report(report.NewMatchReport(newArena(), game.Result{})) // must not panic
}
