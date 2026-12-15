package arena_test

import (
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
)

// hit makes u strike the unit at target with its basic attack.
func hit(t *testing.T, ar *game.Arena, u, target *game.Unit) {
	t.Helper()

	if _, err := ar.UseAbility(game.UseAbilityPayload{
		UnitID:    u.ID,
		AbilityID: ability.BasicMeleeAttack,
		Target:    target.Pos,
	}, u.OwnerID); err != nil {
		t.Fatalf("%s hits %s: %v", u.Name, target.Name, err)
	}
}

// A kill shrinks the gap in unit counts, and with it the Phantom AP owed,
// but must not give back Phantom AP already spent this round.
func TestKillDoesNotRefillSpentPhantomAP(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := put(t, ar, p1.ID, GritID, 0, 0) // ATK 3
	bas := put(t, ar, p2.ID, BasID, 1, 0)   // HP 20: takes the first hits
	july := put(t, ar, p2.ID, JulyID, 0, 1)
	put(t, ar, p2.ID, FletchID, 3, -3)
	july.CurrentHP = 1

	ar.RecalculatePhantomAP()
	if p1.PhantomAP != 2 {
		t.Fatalf("1 unit against 3: Phantom AP = %d, want 2", p1.PhantomAP)
	}

	activate(ar, grit)
	hit(t, ar, grit, bas)  // AP
	hit(t, ar, grit, bas)  // Phantom AP
	hit(t, ar, grit, july) // Phantom AP, kills: 1 against 2 now

	if !july.IsDead {
		t.Fatal("test setup: July should die")
	}
	if p1.PhantomAP != 0 {
		t.Fatalf("after spending 2 and a kill, Phantom AP = %d, want 0", p1.PhantomAP)
	}
}

// The gap the kill leaves is still owed when less was spent.
func TestKillKeepsUnspentPhantomAP(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	grit := put(t, ar, p1.ID, GritID, 0, 0)
	july := put(t, ar, p2.ID, JulyID, 0, 1)
	put(t, ar, p2.ID, BasID, 3, -3)
	put(t, ar, p2.ID, FletchID, -3, 3)
	july.CurrentHP = 1

	ar.RecalculatePhantomAP()
	activate(ar, grit)
	hit(t, ar, grit, july) // AP, kills: 1 against 2

	if p1.PhantomAP != 1 {
		t.Fatalf("nothing spent, 1 against 2: Phantom AP = %d, want 1", p1.PhantomAP)
	}
}

// DisablePhantomAP keeps an outnumbered player at zero Phantom AP.
func TestDisablePhantomAP(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	ar.DisablePhantomAP = true

	put(t, ar, p1.ID, GritID, 0, 0)
	put(t, ar, p2.ID, JulyID, 0, 1)
	put(t, ar, p2.ID, BasID, 3, -3)
	put(t, ar, p2.ID, FletchID, -3, 3)

	ar.RecalculatePhantomAP()
	if p1.PhantomAP != 0 {
		t.Fatalf("1 against 3 with Phantom AP off: Phantom AP = %d, want 0", p1.PhantomAP)
	}
}
