package arena_test

import (
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
)

// useAt has a hero with 4 ATK use ability id at the foe next to them, or at
// themselves.
func useAt(t *testing.T, id ability.ID, self bool) (hero, foe *game.Unit) {
	t.Helper()
	ar, p1, p2 := setupGame(t)
	hero = placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	foe = placeUnit(t, ar, p2.ID, JulyID, 0, 1)
	hero.Abilities = []ability.ID{id}
	var used []ability.ID
	hero.Learn = func(id ability.ID) []game.Lesson {
		used = append(used, id)
		return nil
	}
	hero.CurrentAtk, hero.BaseHP, hero.CurrentHP = 4, 40, 5
	foe.BaseHP, foe.CurrentHP = 40, 40
	ar.Phase = game.PlayPhase
	ar.DisableTurnTimer = true
	activate(ar, hero)
	at := game.HexCoord{R: 1}
	if self {
		at = game.HexCoord{}
	}
	if _, err := ar.UseAbility(game.UseAbilityPayload{UnitID: hero.ID, AbilityID: id, Target: &at}, p1.ID); err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	if len(used) != 1 || used[0] != id {
		t.Errorf("%s is noted as %v", id, used)
	}

	return hero, foe
}

func TestLevelsWorkInBattle(t *testing.T) {
	const top = ability.MaxLevel
	if _, foe := useAt(t, ability.AtLevel(ability.BasicMeleeAttack, 3), false); foe.CurrentHP != 35 {
		t.Errorf("a strike of level 3 left %d HP, want 35", foe.CurrentHP)
	}
	if hero, _ := useAt(t, ability.AtLevel(ability.AdventureHeal, 2), true); hero.CurrentHP != 11 {
		t.Errorf("healed to %d HP, want 11", hero.CurrentHP)
	}
	if hero, _ := useAt(t, ability.AtLevel(ability.AdventureProvoke, 2), true); hero.CurrentShield != 1 {
		t.Errorf("braced with %d Shield, want 1", hero.CurrentShield)
	}
	if hero, _ := useAt(t, ability.AtLevel(ability.AdventureBattleCry, top), true); hero.CurrentAtk != 7 ||
		hero.Statuses[status.Rallied].Duration != 2 {
		t.Errorf("rallied to %d ATK: %+v", hero.CurrentAtk, hero.Statuses[status.Rallied])
	}
	if _, foe := useAt(t, ability.AtLevel(ability.AdventureShieldBash, top), false); foe.CurrentHP != 33 ||
		!foe.HasStatus(status.Stunned) {
		t.Errorf("the bash left %d HP, want 33 and a stun", foe.CurrentHP)
	}
	if _, foe := useAt(t, ability.AtLevel(ability.AdventureVenomBlade, 2), false); foe.Statuses[status.Poisoned].Duration != 5 {
		t.Errorf("the poison is %+v, want 5 strong", foe.Statuses[status.Poisoned])
	}
	if _, foe := useAt(t, ability.AtLevel(ability.AdventureHuntersMark, 5), false); foe.Statuses[status.Marked].Value != 2 {
		t.Errorf("the mark is %+v, want 2 strong", foe.Statuses[status.Marked])
	}
	// A spin and a fireball are the hero's 4 ATK and more, what the weapons shoot is their own.
	for id, want := range map[ability.ID]int{
		ability.AtLevel(ability.AdventureIdolihuSpin, 5):  34,
		ability.AtLevel(ability.AdventureFireball, 5):     34,
		ability.AtLevel(ability.AdventureGangUp, 5):       36,
		ability.AtLevel(ability.AdventureEliminate, 5):    33,
		ability.AtLevel(ability.AdventurePiercingShot, 5): 34,
	} {
		if _, foe := useAt(t, id, false); foe.CurrentHP != want {
			t.Errorf("%s left %d HP, want %d", id, foe.CurrentHP, want)
		}
	}
	for _, id := range []ability.ID{ability.AdventurePurge, ability.AdventureDisrupt} {
		if _, foe := useAt(t, ability.AtLevel(id, 2), false); foe.CurrentHP != 39 {
			t.Errorf("%s left %d HP, want 39", id, foe.CurrentHP)
		}
	}
}

// What a status gave is what it takes back, whoever renews it.
func TestRenewedStatusTakesBackWhatItGave(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	weak := placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	placeUnit(t, ar, p2.ID, JulyID, 3, 0)
	strong := placeUnit(t, ar, p1.ID, JulyID, 0, 1)
	ar.Phase = game.PlayPhase
	ar.DisableTurnTimer = true
	was := weak.CurrentAtk
	for u, level := range map[*game.Unit]int{weak: 1, strong: ability.MaxLevel} {
		id := ability.AtLevel(ability.AdventureBattleCry, level)
		u.Abilities = []ability.ID{id}
		activate(ar, u)
		if _, err := ar.UseAbility(game.UseAbilityPayload{UnitID: u.ID, AbilityID: id}, p1.ID); err != nil {
			t.Fatal(err)
		}
	}
	if given := weak.Statuses[status.Rallied].Value; weak.CurrentAtk != was+given {
		t.Errorf("the rally is worth %d, and gave %d", given, weak.CurrentAtk-was)
	}
}

// An ability goes to its next level as soon as it is learnt, and cools down on.
func TestLessonIsGivenInBattle(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	hero := placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	placeUnit(t, ar, p2.ID, JulyID, 0, 1)
	first, second := ability.AtLevel(ability.AdventureHeal, 1), ability.AtLevel(ability.AdventureHeal, 2)
	hero.Abilities = []ability.ID{ability.BasicMeleeAttack, first}
	hero.Learn = func(ability.ID) []game.Lesson {
		return []game.Lesson{{Ability: second, Better: "heal"}}
	}
	ar.Phase = game.PlayPhase
	ar.DisableTurnTimer = true
	activate(ar, hero)
	at := game.HexCoord{}
	use := game.UseAbilityPayload{UnitID: hero.ID, AbilityID: first, Target: &at}
	if _, err := ar.UseAbility(use, p1.ID); err != nil {
		t.Fatal(err)
	}
	if len(hero.Untold()) != 1 || !hero.HasAbility(first) {
		t.Fatal("the lesson is given too early")
	}

	states := ar.TakeLessons().Global
	if len(states) != 1 || states[0].SetAbility == nil || *states[0].SetAbility != second || states[0].Lesson != "heal" {
		t.Fatalf("the players are told %+v", states)
	}
	if hero.HasAbility(first) || !hero.HasAbility(second) || len(hero.Untold()) != 0 {
		t.Fatalf("the hero can %v", hero.Abilities)
	}
	if cd := ability.ByID(first).Cooldown; hero.Cooldowns[second] != cd || hero.Cooldowns[first] != 0 {
		t.Fatalf("the cooldowns are %v", hero.Cooldowns)
	}

	// Chosen before the lesson came, it is still the ability the hero has.
	hero.SetCooldown(second, 0)
	hero.CurrentAP = 1
	if _, err := ar.UseAbility(use, p1.ID); err != nil {
		t.Fatal(err)
	}
}

// A frenzy the hero is in grows with the skill that makes it, and goes with all it gave.
func TestFrenzyGrowsWithItsSkill(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	hero := placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	july := placeUnit(t, ar, p2.ID, JulyID, 0, 1)
	placeUnit(t, ar, p1.ID, BasID, -1, 0) // the players place them by turns
	foes := []*game.Unit{july, placeUnit(t, ar, p2.ID, FletchID, 1, 0)}
	heal := ability.AtLevel(ability.AdventureHeal, 1)
	hero.Abilities = []ability.ID{ability.BasicMeleeAttack, heal, ability.AtLevel(ability.AdventureFrenzy, 9)}
	hero.CurrentAtk = 4
	ar.Phase = game.PlayPhase
	ar.DisableTurnTimer = true
	activate(ar, hero)
	walk := func(to game.HexCoord) {
		t.Helper()
		hero.CurrentMP = 9
		if _, err := ar.MoveUnit(hero.ID, to, p1.ID); err != nil {
			t.Fatal(err)
		}
	}
	walk(game.HexCoord{Q: 1, R: 1})
	if got := hero.Statuses[status.Frenzied].Value; got != 2 || hero.CurrentAtk != 6 {
		t.Fatalf("a frenzy of %d, %d ATK, want 2 and 6", got, hero.CurrentAtk)
	}

	hero.Learn = func(ability.ID) []game.Lesson {
		return []game.Lesson{{Ability: ability.AtLevel(ability.AdventureFrenzy, 10), Better: "frenzy"}}
	}
	at := hero.PosVal()
	if _, err := ar.UseAbility(game.UseAbilityPayload{UnitID: hero.ID, AbilityID: heal, Target: &at}, p1.ID); err != nil {
		t.Fatal(err)
	}
	told, atk := 0, 0
	for _, st := range ar.TakeLessons().Global {
		if v, ok := st.SetStatusValue[status.Frenzied]; ok {
			told = v
		}
		if st.SetAtk != nil {
			atk = *st.SetAtk
		}
	}
	if got := hero.Statuses[status.Frenzied].Value; got != 3 || told != 3 || hero.CurrentAtk != 7 || atk != 7 {
		t.Errorf("a frenzy of %d (told %d), %d ATK (told %d), want 3 and 7", got, told, hero.CurrentAtk, atk)
	}

	for _, foe := range foes {
		foe.IsDead = true
	}
	walk(game.HexCoord{Q: 2, R: 1})
	if hero.HasStatus(status.Frenzied) || hero.CurrentAtk != 4 {
		t.Errorf("out of the frenzy the hero has %d ATK, want 4", hero.CurrentAtk)
	}
}

// Impatience tells how much it has given in all.
func TestImpatienceCountsWhatItGave(t *testing.T) {
	ar, p1, _ := setupGame(t)
	hero := placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	hero.CurrentAtk = 4
	game.ApplyStatusToUnit(ar, status.Impatience, hero, hero)
	for turn := 1; turn <= 3; turn++ {
		told := 0
		for _, st := range game.OnTurnStart(ar, hero).Global {
			told += st.SetStatusGained[status.Impatience]
		}
		if got := hero.Statuses[status.Impatience].Gained; got != turn || told != turn || hero.CurrentAtk != 4+turn {
			t.Errorf("on turn %d it has given %d (told %d), %d ATK", turn, got, told, hero.CurrentAtk)
		}
	}
}
