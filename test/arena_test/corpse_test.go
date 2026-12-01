package arena_test

import (
	"errors"
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
)

// makeCorpse kills victim with a hit from killer and returns the states of that hit.
func makeCorpse(t *testing.T, ar *game.Arena, killer, victim *game.Unit) game.ApplyStates {
	t.Helper()

	states := ar.DealDamageToUnit(killer, victim, 999)
	if !victim.IsDead {
		t.Fatalf("expected %s to die", victim.Name)
	}

	return states
}

func activate(ar *game.Arena, u *game.Unit) {
	_, idx := ar.PlayerByID(u.OwnerID)
	ar.ActiveUnitID = u.ID
	ar.ActivePlayer = idx
}

func TestDeadUnitBecomesCorpseWithHP(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := placeUnit(t, ar, p1.ID, GritID, 0, 0)
	july := placeUnit(t, ar, p2.ID, JulyID, 0, 1)

	states := makeCorpse(t, ar, grit, july)

	if july.CurrentHP != game.CorpseHP {
		t.Errorf("expected corpse hp %d, got %d", game.CorpseHP, july.CurrentHP)
	}
	if ar.UnitAt(july.PosVal()) != july {
		t.Errorf("expected corpse to stay on board")
	}

	assertStateContains(t, states.Global, stateCases{
		"dead_with_corpse_hp": func(s game.ApplyState) bool {
			return s.ToUnitID == july.ID && s.IsDead && s.SetHP != nil && *s.SetHP == game.CorpseHP
		},
	})
}

func TestCorpseDecaysEveryRound(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := placeUnit(t, ar, p1.ID, GritID, 0, 0)
	july := placeUnit(t, ar, p2.ID, JulyID, 0, 1)
	makeCorpse(t, ar, grit, july)
	pos := july.PosVal()

	for i := 1; i < game.CorpseHP; i++ {
		states := ar.DecayCorpses()
		if july.CurrentHP != game.CorpseHP-i {
			t.Fatalf("round %d: expected corpse hp %d, got %d", i, game.CorpseHP-i, july.CurrentHP)
		}
		if ar.UnitAt(pos) != july {
			t.Fatalf("round %d: corpse removed too early", i)
		}
		assertStateContains(t, states.Global, stateCases{
			"hp_decayed": func(s game.ApplyState) bool {
				return s.ToUnitID == july.ID && s.ChangeHP != nil && *s.ChangeHP == -1
			},
		})
	}

	states := ar.DecayCorpses()
	if ar.UnitAt(pos) != nil {
		t.Fatalf("expected corpse to be removed at 0 hp")
	}
	assertStateContains(t, states.Global, stateCases{
		"corpse_removed": func(s game.ApplyState) bool {
			return s.ToUnitID == july.ID && s.RemoveCorpse
		},
	})

	if states := ar.DecayCorpses(); !states.IsEmpty() {
		t.Errorf("expected no states once corpse is gone, got %+v", states)
	}

	if grit.CurrentHP != grit.BaseHP {
		t.Errorf("alive units must not decay")
	}
}

func TestAttackOwnCorpseTakesOneHPPerHit(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := placeUnit(t, ar, p1.ID, GritID, 0, 0)
	enemy := placeUnit(t, ar, p2.ID, JulyID, 0, 3)
	fletch := placeUnit(t, ar, p1.ID, FletchID, 0, 1)
	makeCorpse(t, ar, enemy, fletch)
	pos := fletch.PosVal()

	if grit.CurrentAtk <= 1 {
		t.Fatalf("test needs an attacker with atk > 1, got %d", grit.CurrentAtk)
	}

	var states game.ApplyStates
	for hit := 1; hit <= game.CorpseHP; hit++ {
		activate(ar, grit)
		grit.CurrentAP = 1
		states = useAbilityAt(t, ar, p1.ID, ability.BasicMeleeAttack, pos)

		if fletch.CurrentHP != game.CorpseHP-hit {
			t.Fatalf("hit %d: expected corpse hp %d, got %d", hit, game.CorpseHP-hit, fletch.CurrentHP)
		}
		if hit < game.CorpseHP && ar.UnitAt(pos) != fletch {
			t.Fatalf("hit %d: corpse removed too early", hit)
		}
	}

	if ar.UnitAt(pos) != nil {
		t.Fatalf("expected corpse to be destroyed after %d hits", game.CorpseHP)
	}
	assertStateContains(t, states.Global, stateCases{
		"corpse_removed": func(s game.ApplyState) bool {
			return s.ToUnitID == fletch.ID && s.RemoveCorpse
		},
	})
}

func TestAttackEnemyCorpse(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	july := placeUnit(t, ar, p1.ID, JulyID, 0, 0)
	enemy := placeUnit(t, ar, p2.ID, FletchID, 0, 2)
	grit := placeUnit(t, ar, p1.ID, GritID, 0, 3)
	makeCorpse(t, ar, grit, enemy)

	activate(ar, july)
	useAbilityAt(t, ar, p1.ID, ability.BasicMagicAttack, enemy.PosVal())

	if enemy.CurrentHP != game.CorpseHP-1 {
		t.Errorf("expected corpse hp %d, got %d", game.CorpseHP-1, enemy.CurrentHP)
	}
}

func TestPushCorpse(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := placeUnit(t, ar, p1.ID, GritID, 0, 0)
	enemy := placeUnit(t, ar, p2.ID, JulyID, 0, 1)
	makeCorpse(t, ar, grit, enemy)

	activate(ar, grit)
	states := useAbilityAt(t, ar, p1.ID, ability.PowerPush, enemy.PosVal())

	to := game.HexCoord{Q: 0, R: 2}
	if enemy.PosVal() != to || ar.UnitAt(to) != enemy {
		t.Fatalf("expected corpse to be pushed to %s, got %s", to, enemy.PosVal())
	}
	if ar.UnitAt(game.HexCoord{Q: 0, R: 1}) != nil {
		t.Fatalf("expected old corpse cell to be empty")
	}
	if len(enemy.Statuses) != 0 {
		t.Errorf("corpse must not get statuses, got %v", enemy.Statuses)
	}
	assertStateContains(t, states.Global, stateCases{
		"moved": func(s game.ApplyState) bool {
			return s.ToUnitID == enemy.ID && s.MoveTo != nil && *s.MoveTo == to
		},
	})
}

func TestSwapWithCorpse(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	mist := placeUnit(t, ar, p1.ID, MistID, 0, 0)
	corpse := placeUnit(t, ar, p2.ID, JulyID, 0, 2)
	grit := placeUnit(t, ar, p1.ID, GritID, 0, 3)
	makeCorpse(t, ar, grit, corpse)

	activate(ar, mist)
	useAbilityAt(t, ar, p1.ID, ability.Translocation, corpse.PosVal())

	if mist.PosVal() != (game.HexCoord{Q: 0, R: 2}) || corpse.PosVal() != (game.HexCoord{Q: 0, R: 0}) {
		t.Fatalf("expected positions to be swapped, mist %s corpse %s", mist.PosVal(), corpse.PosVal())
	}
}

func TestCannotHealCorpse(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	july := placeUnit(t, ar, p1.ID, JulyID, 0, 0)
	enemy := placeUnit(t, ar, p2.ID, GritID, 0, 2)
	fletch := placeUnit(t, ar, p1.ID, FletchID, 0, 1)
	makeCorpse(t, ar, enemy, fletch)

	activate(ar, july)
	_, err := ar.UseAbility(game.UseAbilityPayload{
		UnitID:    july.ID,
		AbilityID: ability.Heal,
		Target:    fletch.Pos,
	}, p1.ID)
	if !errors.Is(err, game.ErrCannotTargetCorpse) {
		t.Fatalf("expected ErrCannotTargetCorpse, got %v", err)
	}
}

func TestEliminateCorpseGivesNoAP(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	silver := placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	enemy := placeUnit(t, ar, p2.ID, JulyID, 0, 1)
	makeCorpse(t, ar, silver, enemy)

	activate(ar, silver)
	useAbilityAt(t, ar, p1.ID, ability.Eliminate, enemy.PosVal())

	if silver.CurrentAP != 0 {
		t.Errorf("expected no AP refund for a corpse, got %d AP", silver.CurrentAP)
	}
	if enemy.CurrentHP != game.CorpseHP-1 {
		t.Errorf("expected Eliminate to take 1 corpse hp, got hp %d", enemy.CurrentHP)
	}
}

func TestSpinHitsCorpses(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := placeUnit(t, ar, p1.ID, GritID, 0, 0)
	enemy := placeUnit(t, ar, p2.ID, JulyID, 1, 0)
	ally := placeUnit(t, ar, p1.ID, FletchID, 0, 1)
	makeCorpse(t, ar, enemy, ally)

	activate(ar, grit)
	useAbility(t, ar, p1.ID, ability.IdolihuSpin)

	if ally.CurrentHP != game.CorpseHP-1 {
		t.Errorf("expected spin to take 1 hp from own corpse, got hp %d", ally.CurrentHP)
	}
	if enemy.CurrentHP != enemy.BaseHP-grit.CurrentAtk {
		t.Errorf("expected enemy to be hit, hp %d", enemy.CurrentHP)
	}
}

func TestBottomlessVialIgnoresKilledUnit(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	july := placeUnit(t, ar, p1.ID, JulyID, 0, 0)
	grit := placeUnit(t, ar, p2.ID, GritID, 0, 3)
	fletch := placeUnit(t, ar, p1.ID, FletchID, 0, 2)
	baseHP := fletch.BaseHP

	makeCorpse(t, ar, grit, fletch)

	if fletch.CurrentHP != game.CorpseHP {
		t.Errorf("expected corpse hp %d, got %d", game.CorpseHP, fletch.CurrentHP)
	}
	if fletch.BaseHP != baseHP {
		t.Errorf("expected base hp %d, got %d", baseHP, fletch.BaseHP)
	}
	if !july.AbilityReady(ability.BottomlessVial) {
		t.Errorf("Bottomless Vial must not trigger (and go on cooldown) for a killed unit")
	}
}

func TestOpportunityIgnoresKilledUnit(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := placeUnit(t, ar, p1.ID, GritID, 0, 0)
	enemy := placeUnit(t, ar, p2.ID, JulyID, 0, 1)
	silver := placeUnit(t, ar, p1.ID, SilverID, 1, 1)

	enemy.CurrentHP = 1
	activate(ar, grit)
	useAbilityAt(t, ar, p1.ID, ability.BasicMeleeAttack, enemy.PosVal())

	if !enemy.IsDead {
		t.Fatalf("expected enemy to die")
	}
	if enemy.CurrentHP != game.CorpseHP {
		t.Errorf("Opportunity must not hit the fresh corpse, corpse hp %d", enemy.CurrentHP)
	}
	if !silver.AbilityReady(ability.Opportunity) {
		t.Errorf("Opportunity must not trigger on a killed unit")
	}
}
