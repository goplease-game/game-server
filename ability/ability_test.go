package ability_test

import (
	"testing"

	"github.com/goplease-game/game-server/ability"
)

// Every registered ability must appear in the catalog exactly once,
// or it would never reach the content server.
func TestCatalogListsEveryAbility(t *testing.T) {
	seen := make(map[ability.ID]bool)
	for _, a := range ability.All() {
		id := a.ID
		if seen[id] {
			t.Errorf("%s is listed twice", id)
		}
		seen[id] = true

		if !ability.Exists(id) {
			t.Errorf("%s is listed but not registered", id)
		}
	}

	for _, id := range ability.Registered() {
		if !seen[id] {
			t.Errorf("%s is registered but not listed in the catalog", id)
		}
	}
}

// A PerRound ability works once per round: its cooldown only marks it as
// used this round, so it must be exactly 1.
func TestPerRoundAbilitiesHaveCooldownOne(t *testing.T) {
	for _, id := range ability.Registered() {
		a := ability.ByID(id)
		if a.PerRound && a.Cooldown != 1 {
			t.Errorf("%s is PerRound with Cooldown %d, want 1", id, a.Cooldown)
		}
	}
}

func TestKindAndRequirement(t *testing.T) {
	cases := []struct {
		id   ability.ID
		kind ability.Kind
		req  ability.AttackReq
	}{
		{ability.BasicMeleeAttack, ability.KindBasic, ability.AttackMelee},
		{ability.BasicMagicAttack, ability.KindBasic, ability.AttackRanged},
		{ability.Heal, ability.KindActive, ability.AttackAny},
		{ability.PiercingShot, ability.KindActive, ability.AttackRanged},
		{ability.Opportunity, ability.KindPassive, ability.AttackMelee},
		{ability.FocusField, ability.KindPassive, ability.AttackAny},
	}

	for _, c := range cases {
		a := ability.ByID(c.id)
		if a.Kind() != c.kind || a.Requirement() != c.req {
			t.Errorf("%s: %s/%s, want %s/%s", c.id, a.Kind(), a.Requirement(), c.kind, c.req)
		}
	}
}

// Every ability has at least one tag, each tag once, so the catalog
// filters never lose it.
func TestEveryAbilityIsTagged(t *testing.T) {
	for _, a := range ability.All() {
		if len(a.Tags) == 0 {
			t.Errorf("%s has no tags", a.ID)
		}

		seen := map[ability.Tag]bool{}
		for _, tag := range a.Tags {
			if seen[tag] {
				t.Errorf("%s has tag %s twice", a.ID, tag)
			}
			seen[tag] = true
		}
	}
}
