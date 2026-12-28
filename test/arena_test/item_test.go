package arena_test

import (
	"errors"
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/api"
)

func TestItemHealsForFreeOnce(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	silver := placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	placeUnit(t, ar, p2.ID, JulyID, 0, 3)
	silver.Item = &game.Item{ID: "potion", Name: "Potion", HealPercent: 25}
	silver.BaseHP, silver.CurrentHP = 11, 11
	ar.Phase = game.PlayPhase
	ar.DisableTurnTimer = true
	activate(ar, silver)

	if _, err := ar.UseItem(p1.ID); !errors.Is(err, game.ErrItemWasted) || silver.Item == nil {
		t.Fatalf("a healthy unit wastes its potion: %v", err)
	}
	silver.CurrentHP = 2
	if _, err := ar.UseItem(p2.ID); !errors.Is(err, game.ErrNotYourTurn) {
		t.Fatalf("the opponent uses the unit's item: %v", err)
	}

	ap := silver.CurrentAP
	s := game.NewSessionFromSnapshot(ar)
	s.Handle(p1.ID, api.UseItemAction, nil)
	if silver.CurrentHP != 4 { // 25% of 11, rounded down, is 2
		t.Errorf("the unit has %d HP, want 4", silver.CurrentHP)
	}
	if silver.CurrentAP != ap || silver.Item != nil || ar.ActingUnit() != silver {
		t.Error("the potion took AP, stayed, or ended the turn")
	}
	for _, m := range drain(s.P1Events) {
		if m.Action == api.ErrorAction {
			t.Errorf("unexpected error: %v", m.Data)
		}
	}
	if _, err := ar.UseItem(p1.ID); !errors.Is(err, game.ErrNoItem) {
		t.Errorf("a potion is drunk twice: %v", err)
	}
}

// A unit with more of the item carries the next one at once, and may use it from
// its next turn on.
func TestNextItemWaitsForTheNextTurn(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	silver := placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	placeUnit(t, ar, p2.ID, JulyID, 0, 3)
	potion, more := &game.Item{ID: "potion", HealPercent: 10}, 1
	silver.Item = potion
	silver.NextItem = func(used *game.Item) *game.Item {
		if more == 0 {
			return nil
		}
		more--

		return used
	}
	silver.BaseHP, silver.CurrentHP = 20, 2
	ar.Phase = game.PlayPhase
	activate(ar, silver)

	st, err := ar.UseItem(p1.ID)
	if err != nil || silver.Item != potion || st.Global[0].NextItem != potion {
		t.Fatalf("the next potion is not there: %v, %v", silver.Item, err)
	}
	if _, err := ar.UseItem(p1.ID); !errors.Is(err, game.ErrItemUsed) || silver.CurrentHP != 4 {
		t.Fatalf("two potions are drunk in a turn: %v, %d HP", err, silver.CurrentHP)
	}
	game.OnTurnStart(ar, silver)
	st, err = ar.UseItem(p1.ID)
	if err != nil || silver.Item != nil || st.Global[0].NextItem != nil || silver.CurrentHP != 6 {
		t.Fatalf("the last potion: %v, %d HP, carries %v", err, silver.CurrentHP, silver.Item)
	}
}
