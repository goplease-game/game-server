package arena_test

import (
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
)

// Cover Fire answers once per round: ending the ranger's own turn does not
// make it ready again, a new round does.
func TestCoverFireOncePerRound(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	fletch := put(t, ar, p1.ID, FletchID, 0, 0)
	july := put(t, ar, p1.ID, JulyID, 0, 1)
	grit := put(t, ar, p2.ID, GritID, 0, 2)
	hp := grit.CurrentHP

	ar.DealDamageToUnit(grit, july, 1)
	if grit.CurrentHP != hp-3 {
		t.Fatalf("first strike: Cover Fire left the attacker with %d HP, want %d", grit.CurrentHP, hp-3)
	}

	endTurn(t, ar, fletch)
	ar.DealDamageToUnit(grit, july, 1)
	if grit.CurrentHP != hp-3 {
		t.Fatalf("Cover Fire fired twice in a round: attacker HP %d, want %d", grit.CurrentHP, hp-3)
	}

	ar.ResetRoundCooldowns()
	if !fletch.AbilityReady(ability.CoverFire) {
		t.Fatalf("Cover Fire is not ready in a new round")
	}
	ar.DealDamageToUnit(grit, july, 1)
	if grit.CurrentHP != hp-6 {
		t.Errorf("new round: attacker HP %d, want %d", grit.CurrentHP, hp-6)
	}
}

// Bottomless Vial works on the first hit of each round: ending the healer's
// own turn does not make it ready again, a new round does.
func TestBottomlessVialOncePerRound(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	july := put(t, ar, p1.ID, JulyID, 0, 0)
	ally := put(t, ar, p1.ID, BasID, 0, 2)
	grit := put(t, ar, p2.ID, GritID, 0, 3)
	maxHP := ally.BaseHP

	ar.DealDamageToUnit(grit, ally, 1)
	if ally.BaseHP != maxHP+2 {
		t.Fatalf("first hit: max HP %d, want %d", ally.BaseHP, maxHP+2)
	}

	endTurn(t, ar, july)
	ar.DealDamageToUnit(grit, ally, 1)
	if ally.BaseHP != maxHP+2 {
		t.Fatalf("Bottomless Vial worked twice in a round: max HP %d, want %d", ally.BaseHP, maxHP+2)
	}

	ar.ResetRoundCooldowns()
	ar.DealDamageToUnit(grit, ally, 1)
	if ally.BaseHP != maxHP+4 {
		t.Errorf("new round: max HP %d, want %d", ally.BaseHP, maxHP+4)
	}
}

func TestStunnedUnitDoesNotCoverFire(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	fletch := put(t, ar, p1.ID, FletchID, 0, 0)
	july := put(t, ar, p1.ID, JulyID, 0, 1)
	grit := put(t, ar, p2.ID, GritID, 0, 2)
	hp := grit.CurrentHP

	game.ApplyStatusToUnit(ar, status.Stunned, grit, fletch)
	ar.DealDamageToUnit(grit, july, 1)

	if grit.CurrentHP != hp {
		t.Errorf("a stunned ranger answered with Cover Fire: attacker HP %d, want %d", grit.CurrentHP, hp)
	}
	if !fletch.AbilityReady(ability.CoverFire) {
		t.Errorf("Cover Fire went on cooldown while stunned")
	}
}

func TestStunnedUnitDoesNotTakeOpportunity(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := put(t, ar, p1.ID, GritID, 0, 0)
	enemy := put(t, ar, p2.ID, JulyID, 0, 1)
	silver := put(t, ar, p1.ID, SilverID, 1, 1)
	hp := enemy.CurrentHP

	game.ApplyStatusToUnit(ar, status.Stunned, enemy, silver)
	ar.DealDamageToUnit(grit, enemy, 1)

	if enemy.CurrentHP != hp-1 {
		t.Errorf("a stunned unit took an Opportunity strike: enemy HP %d, want %d", enemy.CurrentHP, hp-1)
	}
	if !silver.AbilityReady(ability.Opportunity) {
		t.Errorf("Opportunity went on cooldown while stunned")
	}
}

func TestStunnedBodyguardDoesNotGuard(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	guard := put(t, ar, p1.ID, BasID, 0, 0)
	near := put(t, ar, p1.ID, GritID, 0, 1)
	give(guard, ability.Bodyguard)
	enemy := put(t, ar, p2.ID, JulyID, 0, 4)

	game.ApplyStatusToUnit(ar, status.Stunned, enemy, guard)
	near.CurrentShield = 4
	game.OnTurnStart(ar, near)
	endTurn(t, ar, near)

	if near.CurrentShield != 3 {
		t.Errorf("a stunned bodyguard kept the ally's shield: %d, want 3", near.CurrentShield)
	}
}
