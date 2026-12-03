package bot

import (
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
)

// corpseAt puts a dead enemy at (q, r): on the board, not in the queue.
func corpseAt(b *Bot, q, r int) *game.Unit {
	c := enemy(q, r, 5, 1)
	c.IsDead = true
	b.placeUnitAt(c, *c.Pos)

	return c
}

func assertUsesAt(t *testing.T, act *simAction, id ability.ID, at game.HexCoord) {
	t.Helper()

	if act == nil || act.useAbility == nil {
		t.Fatalf("no ability used, want %s", id)
	}
	if act.useAbility.abilityID != id || *act.useAbility.target != at {
		t.Fatalf("used %s at %v, want %s at %v", act.useAbility.abilityID, *act.useAbility.target, id, at)
	}
}

func TestCorpseExplosionGoesForTheCrowdedCorpse(t *testing.T) {
	u := testUnit(botOwner, -3, 0, 10, 2, 3, ability.BasicMagicAttack, ability.CorpseExplosion)
	b := testBot(u, enemy(1, 0, 10, 1), enemy(0, 1, 10, 1), enemy(-3, 3, 10, 1))
	corpseAt(b, -3, 2) // one enemy next to it
	crowded := corpseAt(b, 0, 0)

	assertUsesAt(t, scenarioCorpseExplosion(b, u), ability.CorpseExplosion, crowded.PosVal())
}

func TestCorpseExplosionSkipsOneEnemyWhenAttackHitsHarder(t *testing.T) {
	u := testUnit(botOwner, -3, 0, 10, 5, 3, ability.BasicMagicAttack, ability.CorpseExplosion)
	b := testBot(u, enemy(1, 0, 10, 1))
	corpseAt(b, 0, 0)

	if act := scenarioCorpseExplosion(b, u); act != nil {
		t.Fatalf("exploded a corpse next to one enemy with ATK 5")
	}
}

func TestHookPullsEnemyNextToMeleeAlly(t *testing.T) {
	u := testUnit(botOwner, -3, 0, 10, 2, 3, ability.BasicRangeAttack, ability.GrapplingHook)
	melee := testUnit(botOwner, -2, 1, 10, 3, 3, ability.BasicMeleeAttack)
	e := enemy(0, 0, 10, 1)
	b := testBot(u, melee, e)

	assertUsesAt(t, scenarioHookIntoMelee(b, u), ability.GrapplingHook, e.PosVal())
}

func TestHookSkipsWithoutMeleeAlly(t *testing.T) {
	u := testUnit(botOwner, -3, 0, 10, 2, 3, ability.BasicRangeAttack, ability.GrapplingHook)
	b := testBot(u, enemy(0, 0, 10, 1))

	if act := scenarioHookIntoMelee(b, u); act != nil {
		t.Fatalf("hooked an enemy with no melee ally to meet it")
	}
}

func TestHookRescuesWoundedAlly(t *testing.T) {
	u := testUnit(botOwner, -3, 0, 10, 2, 3, ability.BasicRangeAttack, ability.GrapplingHook)
	wounded := testUnit(botOwner, -1, 0, 10, 2, 3, ability.BasicMeleeAttack)
	wounded.CurrentHP = 3
	b := testBot(u, wounded, enemy(0, 0, 10, 1))

	assertUsesAt(t, scenarioHookRescue(b, u), ability.GrapplingHook, wounded.PosVal())
}

func TestStrikeIgnoresCorpseExplosion(t *testing.T) {
	if strikesUnit(ability.ByID(ability.CorpseExplosion)) {
		t.Fatal("Corpse Explosion counted as a strike on a unit")
	}
}

func TestFireballHitsTwoEnemiesTogether(t *testing.T) {
	u := testUnit(botOwner, -3, 0, 10, 4, 3, ability.BasicMagicAttack, ability.Fireball)
	b := testBot(u, enemy(0, 0, 10, 1), enemy(1, 0, 10, 1))

	act := scenarioFireball(b, u)
	if act == nil || act.useAbility == nil || act.useAbility.abilityID != ability.Fireball {
		t.Fatal("no fireball at two enemies standing together")
	}
	if at := *act.useAbility.target; at.Distance(game.HexCoord{Q: 0, R: 0}) > 1 || at.Distance(game.HexCoord{Q: 1, R: 0}) > 1 {
		t.Fatalf("fireball at %v misses one of the enemies", at)
	}
}

func TestFireballSparesAllies(t *testing.T) {
	u := testUnit(botOwner, -3, 0, 10, 4, 3, ability.BasicMagicAttack, ability.Fireball)
	ally := testUnit(botOwner, 0, 1, 2, 1, 3, ability.BasicMeleeAttack) // dies to the splash
	b := testBot(u, ally, enemy(0, 0, 10, 1))

	if act := scenarioFireball(b, u); act != nil {
		t.Fatalf("fireball at %v: one enemy is no better than a basic attack", *act.useAbility.target)
	}
}
