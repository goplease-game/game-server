package arena_test

import (
	"encoding/json"
	"errors"
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
	"github.com/goplease-game/game-server/api"
	"github.com/goplease-game/game-server/ds"
)

// give adds abilities to a unit of the default party.
func give(u *game.Unit, ids ...ability.ID) {
	u.Abilities = append(u.Abilities, ids...)
}

// endTurn ends u's turn as its owner.
func endTurn(t *testing.T, ar *game.Arena, u *game.Unit) {
	t.Helper()

	activate(ar, u)
	if _, err := ar.EndTurn(u.OwnerID); err != nil {
		t.Fatalf("end turn of %s: %v", u.Name, err)
	}
}

func poison(u *game.Unit) int {
	return u.Statuses[status.Poisoned].Duration
}

func TestVenomBladePoisonsForATKPastShield(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := put(t, ar, p1.ID, GritID, 0, 0) // ATK 3
	bas := put(t, ar, p2.ID, BasID, 0, 1)   // HP 20
	give(grit, ability.VenomBlade)
	bas.CurrentShield = 5

	activate(ar, grit)
	states := useAbilityAt(t, ar, p1.ID, ability.VenomBlade, bas.PosVal())

	if bas.CurrentHP != 20 {
		t.Fatalf("Venom Blade dealt %d damage on the hit, want none", 20-bas.CurrentHP)
	}
	if poison(bas) != 3 {
		t.Fatalf("poison strength = %d, want Grit's ATK 3", poison(bas))
	}
	assertStateContains(t, states.Global, stateCases{
		"strength_sent": func(s game.ApplyState) bool {
			return s.ToUnitID == bas.ID && s.SetStatusDuration[status.Poisoned] == 3
		},
	})

	// 3, 2, 1: the poison ticks at the start of Bas's turns and weakens after each.
	wantHP := 20
	for _, dmg := range []int{3, 2, 1} {
		shield := bas.CurrentShield
		game.OnTurnStart(ar, bas)
		wantHP -= dmg
		if bas.CurrentHP != wantHP {
			t.Fatalf("after a %d tick HP = %d, want %d", dmg, bas.CurrentHP, wantHP)
		}
		if bas.CurrentShield != shield {
			t.Fatalf("the poison took shield: %d -> %d", shield, bas.CurrentShield)
		}
		endTurn(t, ar, bas)
	}

	if bas.HasStatus(status.Poisoned) {
		t.Fatalf("poison should wear off at 0, strength %d left", poison(bas))
	}
}

func TestVenomBladeKeepsStrongerPoison(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := put(t, ar, p1.ID, GritID, 0, 0)   // ATK 3
	julyP1 := put(t, ar, p1.ID, JulyID, 1, 0) // ATK 1
	bas := put(t, ar, p2.ID, BasID, 0, 1)

	game.ApplyStatusToUnit(ar, status.Poisoned, grit, bas)
	game.ApplyStatusToUnit(ar, status.Poisoned, julyP1, bas)
	if poison(bas) != 3 {
		t.Fatalf("a weaker poison replaced a stronger one: strength %d, want 3", poison(bas))
	}

	bas.Statuses[status.Poisoned] = status.Value{Duration: 1, Status: status.ByType(status.Poisoned)}
	game.ApplyStatusToUnit(ar, status.Poisoned, grit, bas)
	if poison(bas) != 3 {
		t.Fatalf("a stronger poison did not replace a weaker one: strength %d, want 3", poison(bas))
	}
}

func TestPurifyRemovesPoison(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := put(t, ar, p1.ID, GritID, 0, 0)
	july := put(t, ar, p2.ID, JulyID, 0, 1)
	game.ApplyStatusToUnit(ar, status.Poisoned, grit, july)

	activate(ar, july)
	useAbilityAt(t, ar, p2.ID, ability.Purify, july.PosVal())

	if july.HasStatus(status.Poisoned) {
		t.Fatal("Purify left the poison")
	}
}

// A unit the poison kills at the start of its turn never acts: the turn
// goes to the next unit.
func TestPoisonKillAtTurnStartMovesTurnOn(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := put(t, ar, p1.ID, GritID, 0, 0)
	july := put(t, ar, p2.ID, JulyID, 0, 1)
	fletch := put(t, ar, p2.ID, FletchID, 0, 3)
	bas := put(t, ar, p1.ID, BasID, -3, 0)
	ar.UnitsQueue = []*game.Unit{grit, july, fletch, bas}

	july.CurrentHP = 2
	game.ApplyStatusToUnit(ar, status.Poisoned, grit, july)

	ar.Phase = game.PlayPhase
	ar.DisableTurnTimer = true
	activate(ar, grit)
	s := game.NewSessionFromSnapshot(ar)

	data, err := json.Marshal(game.EndTurnPayload{UnitID: grit.ID})
	if err != nil {
		t.Fatal(err)
	}
	s.Handle(p1.ID, api.EndTurnAction, data)

	if !july.IsDead {
		t.Fatalf("poison should have killed July, HP %d", july.CurrentHP)
	}
	if ar.ActiveUnitID != fletch.ID {
		t.Fatalf("expected Fletch's turn after July died, active is %s", ar.ActiveUnitID)
	}
	for _, m := range drain(s.P2Events) {
		if m.Action == api.ErrorAction {
			t.Errorf("unexpected error: %v", m.Data)
		}
	}
}

func TestHasteAddsMovePointForGood(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := put(t, ar, p1.ID, GritID, 0, 0) // MP 3
	mist := put(t, ar, p2.ID, MistID, 0, 2)
	give(grit, ability.Haste)

	activate(ar, grit)
	useAbilityAt(t, ar, p1.ID, ability.Haste, grit.PosVal())

	if grit.BaseMP != 4 || grit.CurrentMP != 4 {
		t.Fatalf("after Haste MP = %d/%d, want 4/4", grit.CurrentMP, grit.BaseMP)
	}

	// It lasts: the next turn starts with 4 MP.
	endTurn(t, ar, grit)
	game.OnTurnStart(ar, grit)
	if grit.CurrentMP != 4 {
		t.Fatalf("next turn MP = %d, want 4", grit.CurrentMP)
	}

	// It does not stack.
	grit.SetCooldown(ability.Haste, 0)
	grit.CurrentAP = 1
	activate(ar, grit)
	_, err := ar.UseAbility(game.UseAbilityPayload{AbilityID: ability.Haste, Target: grit.Pos}, p1.ID)
	if !errors.Is(err, game.ErrAlreadyHasted) {
		t.Fatalf("second Haste: err = %v, want ErrAlreadyHasted", err)
	}

	// Purge takes it away.
	activate(ar, mist)
	useAbilityAt(t, ar, p2.ID, ability.Purge, grit.PosVal())
	if grit.BaseMP != 3 || grit.HasStatus(status.Hasted) {
		t.Fatalf("after Purge base MP = %d, hasted %v; want 3, false", grit.BaseMP, grit.HasStatus(status.Hasted))
	}
}

func TestDisruptLeavesOnlyBasicAttack(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := put(t, ar, p1.ID, GritID, 0, 0)
	bas := put(t, ar, p2.ID, BasID, 0, 1)
	give(grit, ability.Disrupt)

	activate(ar, grit)
	useAbilityAt(t, ar, p1.ID, ability.Disrupt, bas.PosVal())

	activate(ar, bas)
	_, err := ar.UseAbility(game.UseAbilityPayload{AbilityID: ability.Fortify}, p2.ID)
	if !errors.Is(err, game.ErrDisrupted) {
		t.Fatalf("Fortify while disrupted: err = %v, want ErrDisrupted", err)
	}

	useAbilityAt(t, ar, p2.ID, ability.BasicMeleeAttack, grit.PosVal())

	endTurn(t, ar, bas)
	if bas.HasStatus(status.Disrupted) {
		t.Fatal("Disrupt should end with the disrupted unit's turn")
	}
}

func TestExecutionerHitsWoundedEnemiesHarder(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := put(t, ar, p1.ID, GritID, 0, 0) // ATK 3
	bas := put(t, ar, p2.ID, BasID, 0, 1)   // HP 20
	ally := put(t, ar, p1.ID, BasID, 1, 0)
	give(grit, ability.Executioner)

	bas.CurrentHP = 11 // above half
	ar.DealDamageToUnit(grit, bas, 3)
	if bas.CurrentHP != 8 {
		t.Fatalf("hit above half HP left %d HP, want 8", bas.CurrentHP)
	}

	bas.CurrentHP = 10 // exactly half
	ar.DealDamageToUnit(grit, bas, 3)
	if bas.CurrentHP != 6 {
		t.Fatalf("hit at half HP left %d HP, want 6", bas.CurrentHP)
	}

	ally.CurrentHP = 5 // allies get no bonus
	ar.DealDamageToUnit(grit, ally, 3)
	if ally.CurrentHP != 2 {
		t.Fatalf("hit on a wounded ally left %d HP, want 2", ally.CurrentHP)
	}
}

func TestBodyguardKeepsNeighbourShield(t *testing.T) {
	ar, p1, _ := setupGame(t)

	guard := put(t, ar, p1.ID, BasID, 0, 0)
	near := put(t, ar, p1.ID, GritID, 0, 1)
	far := put(t, ar, p1.ID, FletchID, -2, 0)
	give(guard, ability.Bodyguard)

	for _, u := range []*game.Unit{guard, near, far} {
		u.CurrentShield = 4
		game.OnTurnStart(ar, u)
		endTurn(t, ar, u)
	}

	if near.CurrentShield != 4 {
		t.Errorf("guarded ally shield = %d, want 4", near.CurrentShield)
	}
	if far.CurrentShield != 3 {
		t.Errorf("unguarded ally shield = %d, want 3", far.CurrentShield)
	}
	if guard.CurrentShield != 3 {
		t.Errorf("the bodyguard guarded itself: shield %d, want 3", guard.CurrentShield)
	}

	// Away from the bodyguard the shield decays again.
	game.OnTurnStart(ar, far)
	endTurn(t, ar, far)
	if far.CurrentShield != 2 {
		t.Errorf("unguarded ally shield after two turns = %d, want 2", far.CurrentShield)
	}
}

// What counts is where the ally ends its turn: walking up to the bodyguard
// keeps the shield that very turn, walking away loses it.
func TestBodyguardGuardsWhereTheTurnEnds(t *testing.T) {
	ar, p1, _ := setupGame(t)

	guard := put(t, ar, p1.ID, BasID, 0, 0)
	give(guard, ability.Bodyguard)
	comer := put(t, ar, p1.ID, GritID, 0, 3)
	leaver := put(t, ar, p1.ID, FletchID, 1, 0)

	for _, c := range []struct {
		u          *game.Unit
		to         game.HexCoord
		wantShield int
	}{
		{comer, game.HexCoord{Q: 0, R: 1}, 4},
		{leaver, game.HexCoord{Q: 2, R: 0}, 3},
	} {
		c.u.CurrentShield = 4
		activate(ar, c.u)
		game.OnTurnStart(ar, c.u)
		c.u.CurrentMP = 3
		if _, err := ar.MoveUnit(c.u.ID, c.to, c.u.OwnerID); err != nil {
			t.Fatalf("%s moves to %v: %v", c.u.Name, c.to, err)
		}
		endTurn(t, ar, c.u)

		if c.u.CurrentShield != c.wantShield {
			t.Errorf("%s ended its turn at %v: shield %d, want %d", c.u.Name, c.to, c.u.CurrentShield, c.wantShield)
		}
	}
}

func TestSteadyAimRewardsStandingStill(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	fletch := put(t, ar, p1.ID, FletchID, 0, 0) // ATK 3, MP 2
	bas := put(t, ar, p2.ID, BasID, 0, 3)       // HP 20
	give(fletch, ability.SteadyAim)

	activate(ar, fletch)
	game.OnTurnStart(ar, fletch)
	fletch.CurrentAP = 1
	useAbilityAt(t, ar, p1.ID, ability.BasicRangeAttack, bas.PosVal())
	if bas.CurrentHP != 16 {
		t.Fatalf("shot without moving left %d HP, want 16", bas.CurrentHP)
	}

	// Moving this turn loses the bonus.
	fletch.CurrentAP = 1
	if _, err := ar.MoveUnit(fletch.ID, game.HexCoord{Q: 1, R: 0}, p1.ID); err != nil {
		t.Fatal(err)
	}
	useAbilityAt(t, ar, p1.ID, ability.BasicRangeAttack, bas.PosVal())
	if bas.CurrentHP != 13 {
		t.Fatalf("shot after moving left %d HP, want 13", bas.CurrentHP)
	}

	// A new turn brings it back.
	endTurn(t, ar, fletch)
	activate(ar, fletch)
	game.OnTurnStart(ar, fletch)
	fletch.CurrentAP = 1
	useAbilityAt(t, ar, p1.ID, ability.BasicRangeAttack, bas.PosVal())
	if bas.CurrentHP != 9 {
		t.Fatalf("shot on a new turn left %d HP, want 9", bas.CurrentHP)
	}
}

// put places a unit like placeUnit, whoever's turn to place it is.
func put(t *testing.T, ar *game.Arena, playerID ds.ID, templateID, q, r int) *game.Unit {
	t.Helper()

	_, idx := ar.PlayerByID(playerID)
	ar.Players[0].UnitsPlacedThisRound = idx
	ar.Players[1].UnitsPlacedThisRound = 0

	return placeUnit(t, ar, playerID, templateID, q, r)
}

func TestGrapplingHookPullsEnemyAndHurtsIt(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	fletch := put(t, ar, p1.ID, FletchID, -2, 0)
	bas := put(t, ar, p2.ID, BasID, 1, 0) // 3 cells away, HP 20
	give(fletch, ability.GrapplingHook)

	activate(ar, fletch)
	useAbilityAt(t, ar, p1.ID, ability.GrapplingHook, bas.PosVal())

	if want := (game.HexCoord{Q: -1, R: 0}); bas.PosVal() != want {
		t.Fatalf("pulled to %v, want %v next to the hook", bas.PosVal(), want)
	}
	if ar.UnitAt(game.HexCoord{Q: 1, R: 0}) != nil || ar.UnitAt(bas.PosVal()) != bas {
		t.Fatal("the board does not follow the pull")
	}
	if bas.CurrentHP != 19 {
		t.Fatalf("enemy HP = %d, want 19", bas.CurrentHP)
	}
}

func TestGrapplingHookStopsNextToCaster(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	fletch := put(t, ar, p1.ID, FletchID, -2, 0)
	bas := put(t, ar, p2.ID, BasID, 0, 0) // 2 cells away: one step is enough
	give(fletch, ability.GrapplingHook)

	activate(ar, fletch)
	useAbilityAt(t, ar, p1.ID, ability.GrapplingHook, bas.PosVal())

	if want := (game.HexCoord{Q: -1, R: 0}); bas.PosVal() != want {
		t.Fatalf("pulled to %v, want %v", bas.PosVal(), want)
	}
}

func TestGrapplingHookIsStoppedByUnitInTheWay(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	fletch := put(t, ar, p1.ID, FletchID, -2, 0)
	put(t, ar, p1.ID, GritID, 0, 0) // blocks the only closer cell
	bas := put(t, ar, p2.ID, BasID, 1, 0)
	give(fletch, ability.GrapplingHook)

	activate(ar, fletch)
	useAbilityAt(t, ar, p1.ID, ability.GrapplingHook, bas.PosVal())

	if want := (game.HexCoord{Q: 1, R: 0}); bas.PosVal() != want {
		t.Fatalf("a blocked pull moved the enemy to %v", bas.PosVal())
	}
	if bas.CurrentHP != 19 {
		t.Fatalf("a blocked pull still hurts: HP %d, want 19", bas.CurrentHP)
	}
}

func TestGrapplingHookPullsAlliesAndCorpsesUnharmed(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	fletch := put(t, ar, p1.ID, FletchID, -2, 0)
	grit := put(t, ar, p1.ID, GritID, 1, 0)
	july := put(t, ar, p2.ID, JulyID, -2, 3)
	give(fletch, ability.GrapplingHook)
	makeCorpse(t, ar, grit, july)

	activate(ar, fletch)
	useAbilityAt(t, ar, p1.ID, ability.GrapplingHook, grit.PosVal())
	if grit.PosVal() == (game.HexCoord{Q: 1, R: 0}) || grit.CurrentHP != grit.BaseHP {
		t.Fatalf("ally: at %v with %d HP, want pulled and unharmed", grit.PosVal(), grit.CurrentHP)
	}

	fletch.SetCooldown(ability.GrapplingHook, 0)
	fletch.CurrentAP = 1
	corpseAt := july.PosVal()
	useAbilityAt(t, ar, p1.ID, ability.GrapplingHook, corpseAt)
	if july.PosVal() == corpseAt || july.CurrentHP != game.CorpseHP {
		t.Fatalf("corpse: at %v with %d HP, want pulled and unharmed", july.PosVal(), july.CurrentHP)
	}
}

func TestCorpseExplosionHurtsEnemiesNextToCorpse(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	mist := put(t, ar, p1.ID, MistID, -2, 0)
	july := put(t, ar, p2.ID, JulyID, 0, 0)      // becomes the corpse
	bas := put(t, ar, p2.ID, BasID, 1, 0)        // enemy next to it, HP 20
	grit := put(t, ar, p1.ID, GritID, 0, 1)      // ally next to it
	fletch := put(t, ar, p2.ID, FletchID, -1, 1) // another corpse next to it
	give(mist, ability.CorpseExplosion)
	makeCorpse(t, ar, grit, july)
	makeCorpse(t, ar, grit, fletch)

	activate(ar, mist)
	gritHP := grit.CurrentHP // Cover Fire hit it while the corpses were made
	useAbilityAt(t, ar, p1.ID, ability.CorpseExplosion, july.PosVal())

	if ar.UnitAt(game.HexCoord{Q: 0, R: 0}) != nil {
		t.Fatal("the exploded corpse is still on the board")
	}
	if bas.CurrentHP != 17 {
		t.Errorf("enemy HP = %d, want 17", bas.CurrentHP)
	}
	if grit.CurrentHP != gritHP {
		t.Errorf("the blast hurt an ally: HP %d", grit.CurrentHP)
	}
	if fletch.CurrentHP != game.CorpseHP-1 {
		t.Errorf("neighbour corpse HP = %d, want %d", fletch.CurrentHP, game.CorpseHP-1)
	}
}

func TestCorpseExplosionNeedsCorpse(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	mist := put(t, ar, p1.ID, MistID, -2, 0)
	bas := put(t, ar, p2.ID, BasID, 0, 0)
	give(mist, ability.CorpseExplosion)

	activate(ar, mist)
	_, err := ar.UseAbility(game.UseAbilityPayload{AbilityID: ability.CorpseExplosion, Target: bas.Pos}, p1.ID)
	if !errors.Is(err, game.ErrMustTargetCorpse) {
		t.Fatalf("on a living unit: err = %v, want ErrMustTargetCorpse", err)
	}
}

func TestFireballHitsCenterAndEveryoneAround(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	fletch := put(t, ar, p1.ID, FletchID, -3, 0)
	bas := put(t, ar, p2.ID, BasID, 0, 0)   // the center
	july := put(t, ar, p2.ID, JulyID, 1, 0) // enemy next to it
	july.Abilities = []ability.ID{ability.BasicMagicAttack} // no Bottomless Vial heal
	grit := put(t, ar, p1.ID, GritID, 0, 1) // ally next to it
	mist := put(t, ar, p1.ID, MistID, 2, 0) // two cells away: untouched
	give(fletch, ability.Fireball)
	fletch.CurrentAtk = 5
	hp := map[*game.Unit]int{}
	for _, u := range []*game.Unit{bas, july, grit, mist} {
		u.CurrentShield = 0
		hp[u] = u.CurrentHP
	}

	activate(ar, fletch)
	useAbilityAt(t, ar, p1.ID, ability.Fireball, bas.PosVal())

	want := map[*game.Unit]int{bas: 5, july: 2, grit: 2, mist: 0}
	for u, dmg := range want {
		if got := hp[u] - u.CurrentHP; got != dmg {
			t.Errorf("%s took %d damage, want %d", u.Name, got, dmg)
		}
	}
}

func TestFireballCanTargetEmptyCellAndHurtsCaster(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	fletch := put(t, ar, p1.ID, FletchID, -1, 0)
	bas := put(t, ar, p2.ID, BasID, 1, 0)
	give(fletch, ability.Fireball)
	fletch.CurrentAtk = 1
	fletch.CurrentShield, bas.CurrentShield = 0, 0
	fletchHP, basHP := fletch.CurrentHP, bas.CurrentHP

	activate(ar, fletch)
	useAbilityAt(t, ar, p1.ID, ability.Fireball, game.HexCoord{Q: 0, R: 0})

	if fletch.CurrentHP != fletchHP-1 || bas.CurrentHP != basHP-1 {
		t.Errorf("HP caster %d->%d, enemy %d->%d; want both -1 (splash is at least 1)",
			fletchHP, fletch.CurrentHP, basHP, bas.CurrentHP)
	}
}
