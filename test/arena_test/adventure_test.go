package arena_test

import (
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
)

// The adventure's abilities work as those they are made after, under IDs of
// their own.
func TestAdventureAbilitiesWork(t *testing.T) {
	use := func(id ability.ID, at game.HexCoord) (hero, foe *game.Unit) {
		t.Helper()
		ar, p1, p2 := setupGame(t)
		hero = placeUnit(t, ar, p1.ID, SilverID, 0, 0)
		foe = placeUnit(t, ar, p2.ID, JulyID, 0, 1)
		hero.Abilities = append(hero.Abilities, id)
		hero.BaseHP, hero.CurrentHP = 20, 5
		foe.BaseHP, foe.CurrentHP = 20, 20
		ar.Phase = game.PlayPhase
		ar.DisableTurnTimer = true
		activate(ar, hero)
		_, err := ar.UseAbility(game.UseAbilityPayload{UnitID: hero.ID, AbilityID: id, Target: &at}, p1.ID)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if ab := ability.ByID(id); hero.Cooldowns[id] != ab.Cooldown {
			t.Errorf("%s has cooldown %d, want %d", id, hero.Cooldowns[id], ab.Cooldown)
		}

		return hero, foe
	}
	self, enemy := game.HexCoord{}, game.HexCoord{R: 1}

	if hero, _ := use(ability.AdventureHeal, self); hero.CurrentHP != 10 {
		t.Errorf("healed to %d HP, want 10", hero.CurrentHP)
	}
	if hero, _ := use(ability.AdventureFortify, self); hero.CurrentShield != 4 {
		t.Errorf("fortified to %d shield, want 4", hero.CurrentShield)
	}
	for _, id := range []ability.ID{
		ability.AdventureShieldBash, ability.AdventureHuntersMark, ability.AdventureVenomBlade, ability.AdventureDisrupt,
	} {
		if _, foe := use(id, enemy); !foe.HasStatus(ability.ByID(id).Effect.ApplyStatus) {
			t.Errorf("%s did not take", id)
		}
	}
	if _, foe := use(ability.AdventurePowerPush, enemy); foe.CurrentHP != 18 || foe.PosVal() != (game.HexCoord{R: 2}) {
		t.Errorf("pushed to %s with %d HP", foe.PosVal(), foe.CurrentHP)
	}
	for _, id := range []ability.ID{
		ability.AdventureProvoke, ability.AdventureBattleCry, ability.AdventurePurify, ability.AdventureHaste,
	} {
		use(id, self)
	}
	use(ability.AdventurePurge, enemy)
	use(ability.AdventureShadowStep, game.HexCoord{Q: 1, R: 1})
}

func TestAdventurePassivesWork(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	hero := placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	foe := placeUnit(t, ar, p2.ID, JulyID, 0, 1)
	hero.Abilities = append(hero.Abilities, ability.AdventureExecutioner, ability.AdventureUndyingWill)
	foe.BaseHP, foe.CurrentHP = 20, 10

	ar.DealDamageToUnit(hero, foe, 2)
	if foe.CurrentHP != 7 {
		t.Errorf("the executioner left %d HP, want 7", foe.CurrentHP)
	}
	ar.DealDamageToUnit(foe, hero, 100)
	if hero.IsDead || hero.CurrentHP != 1 || hero.CurrentShield != 10 {
		t.Error("the hero's undying will did not save them")
	}
}
