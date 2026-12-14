package arena_test

import (
	"encoding/json"
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/api"
)

func TestLoseOnFirstDeath(t *testing.T) {
	for _, tc := range []struct {
		name  string
		flag  bool
		loser int
	}{
		{"off: the player still has units", false, -1},
		{"on: the player loses one unit", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ar, p1, p2 := setupGame(t)
			ar.LoseOnFirstDeath = tc.flag

			grit := put(t, ar, p1.ID, GritID, 0, 0)
			put(t, ar, p1.ID, BasID, -1, 0)
			july := put(t, ar, p2.ID, JulyID, 0, 1)

			if got := ar.CheckGameOver(); got != -1 {
				t.Fatalf("before any death the loser is %d, want none", got)
			}

			makeCorpse(t, ar, july, grit)

			if got := ar.CheckGameOver(); got != tc.loser {
				t.Fatalf("loser = %d, want %d", got, tc.loser)
			}
		})
	}
}

// The flag is about the player's own units: the opponent losing one does not end the game.
func TestLoseOnFirstDeathIgnoresOpponentLosses(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	ar.LoseOnFirstDeath = true

	grit := put(t, ar, p1.ID, GritID, 0, 0)
	july := put(t, ar, p2.ID, JulyID, 0, 1)
	put(t, ar, p2.ID, BasID, 1, 1)

	makeCorpse(t, ar, grit, july)

	if got := ar.CheckGameOver(); got != -1 {
		t.Fatalf("loser = %d, want none", got)
	}
}

// A kill that ends the game is announced once: the end_turn the killer's
// owner sends after it must not announce the game over again. The bot
// closed its transport twice on that and crashed the game.
func TestGameOverAnnouncedOnce(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	ar.LoseOnFirstDeath = true

	grit := put(t, ar, p2.ID, GritID, 0, 0)
	july := put(t, ar, p1.ID, JulyID, 0, 1)
	put(t, ar, p1.ID, BasID, -3, 0)

	july.CurrentHP = 1
	ar.Phase = game.PlayPhase
	ar.DisableTurnTimer = true
	activate(ar, grit)

	s := game.NewSessionFromSnapshot(ar)

	handle := func(action api.Action, payload any) {
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		s.Handle(p2.ID, action, data)
	}
	handle(api.UseAbilityAction, game.UseAbilityPayload{UnitID: grit.ID, AbilityID: ability.BasicMeleeAttack, Target: july.Pos})
	handle(api.EndTurnAction, game.EndTurnPayload{UnitID: grit.ID})

	wins := 0
	for _, m := range drain(s.P2Events) {
		if m.Action == api.YouWinAction {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("you_win sent %d times, want once", wins)
	}
}
