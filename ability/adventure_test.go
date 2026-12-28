package ability_test

import (
	"testing"

	"github.com/goplease-game/game-server/ability"
)

// The adventure's abilities are a list apart: the arena's catalog has none
// of them, and a party cannot take one.
func TestAdventureAbilitiesAreApart(t *testing.T) {
	for _, id := range ability.RegisteredAdventure() {
		a := ability.ByID(id)
		if a.ID != id || a.Name == "" || a.Description == "" || len(a.Tags) == 0 {
			t.Errorf("%s is not a whole ability: %+v", id, a)
		}
		if ability.Exists(id) {
			t.Errorf("%s can be taken in the arena", id)
		}
		if a.PerRound && a.Cooldown != 1 {
			t.Errorf("%s is PerRound with Cooldown %d, want 1", id, a.Cooldown)
		}
		if a.Base == ability.Unknown { // of its own
			if !id.Is(id) || a.Looks == ability.Unknown {
				t.Errorf("%s has no looks: %+v", id, a)
			}
			continue
		}
		if !ability.Exists(a.Base) || !id.Is(a.Base) || !id.Is(id) || a.Base.Is(id) {
			t.Errorf("%s is not made after %s", id, a.Base)
		}
		if a.IsPassive != ability.ByID(a.Base).IsPassive {
			t.Errorf("%s and %s are not of one kind", id, a.Base)
		}
	}
}
