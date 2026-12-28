package ability_test

import (
	"strings"
	"testing"

	"github.com/goplease-game/game-server/ability"
)

func TestAbilitiesHaveLevels(t *testing.T) {
	ids := append(ability.RegisteredAdventure(),
		ability.BasicMeleeAttack, ability.BasicRangeAttack, ability.BasicMagicAttack)
	for _, id := range ids {
		first := ability.ByID(id)
		var last ability.Ability
		for n := 1; n <= ability.MaxLevel; n++ {
			at := ability.AtLevel(id, n)
			a := ability.ByID(at)
			if a.ID != at || a.Level != n || at.Plain() != id || !at.Is(id) || !at.Is(a.Base) || a.Picture() != first.Picture() {
				t.Errorf("%s is %+v", at, a)
			}
			if a.Kind() != first.Kind() || a.PerRound != first.PerRound || len(a.Tags) == 0 || ability.Exists(at) {
				t.Errorf("%s is not of a kind with %s", at, id)
			}
			if strings.ContainsAny(a.Description, "{}[]") {
				t.Errorf("%s says %q", at, a.Description)
			}
			if first.Cooldown > 0 && a.Cooldown < 1 || first.PerRound && a.Cooldown != 1 {
				t.Errorf("%s has cooldown %d", at, a.Cooldown)
			}
			last = a
		}
		if last.Effect == first.Effect && last.Range == first.Range && last.AreaRadius == first.AreaRadius {
			t.Errorf("%s is no better at the top", id)
		}
	}
	if a := ability.ByID(ability.BasicMeleeAttack); a.Level != 0 || a.Base != ability.Unknown {
		t.Errorf("the arena's strike has changed: %+v", a)
	}
	if a := ability.ByID(ability.AtLevel(ability.AdventureHeal, 4)); a.Effect.HealHP != 7 || a.Range != 4 ||
		a.Description != "Restores 7 HP to the target ally or self." {
		t.Errorf("Heal at level 4 is %+v", a)
	}
	if id := ability.AtLevel(ability.AdventureHeal, 99); id != ability.AtLevel(ability.AdventureHeal, ability.MaxLevel) {
		t.Errorf("past the top is %s", id)
	}
}
