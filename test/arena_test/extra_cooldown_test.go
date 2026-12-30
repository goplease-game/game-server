package arena_test

import (
	"testing"

	"github.com/goplease-game/game-server/ability"
)

// A unit with an extra cooldown waits longer, whatever the level of the ability.
func TestExtraCooldown(t *testing.T) {
	fortify := ability.AtLevel(ability.AdventureFortify, 7)
	for _, extra := range []int{0, 1, 2} {
		ar, p1, _ := setupGame(t)
		u := placeUnit(t, ar, p1.ID, BasID, 0, 0)
		u.Abilities = []ability.ID{fortify}
		u.ExtraCooldown = map[ability.ID]int{ability.AdventureFortify: extra}
		ar.ActiveUnitID = u.ID
		useAbilityAt(t, ar, p1.ID, fortify, u.PosVal())
		if got, want := u.Cooldowns[fortify], ability.ByID(fortify).Cooldown+extra; got != want {
			t.Errorf("%d longer: it waits %d turns, want %d", extra, got, want)
		}
	}
}
