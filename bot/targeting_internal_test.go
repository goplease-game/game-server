package bot

import (
	"encoding/json"
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
	"github.com/goplease-game/game-server/ds"
)

var (
	botOwner = ds.NewID()
	oppOwner = ds.NewID()
)

// testUnit is a unit standing at (q, r) with one action point.
func testUnit(owner ds.ID, q, r, hp, atk, mp int, abilities ...ability.ID) *game.Unit {
	return &game.Unit{
		ID:         ds.NewID(),
		OwnerID:    owner,
		BaseHP:     hp,
		CurrentHP:  hp,
		BaseAtk:    atk,
		CurrentAtk: atk,
		BaseAP:     1,
		CurrentAP:  1,
		BaseMP:     mp,
		CurrentMP:  mp,
		Pos:        &game.HexCoord{Q: q, R: r},
		Abilities:  abilities,
	}
}

// enemy is an opponent's unit without abilities.
func enemy(q, r, hp, atk int) *game.Unit {
	return testUnit(oppOwner, q, r, hp, atk, 3, ability.BasicMeleeAttack)
}

func testBot(units ...*game.Unit) *Bot {
	b := &Bot{state: &gameState{board: game.NewBoard(), player: &game.Player{}}}
	for _, u := range units {
		b.placeUnitAt(u, *u.Pos)
		b.addUnitToQueue(u)
	}

	return b
}

func TestPriorityTargetPrefersAdjacentOverWeakerOutOfReach(t *testing.T) {
	u := testUnit(botOwner, -2, 0, 10, 1, 3, ability.BasicMeleeAttack)
	near := enemy(-1, 0, 10, 1)
	far := enemy(3, 0, 6, 1) // five steps away: out of reach this turn
	b := testBot(u, near, far)

	if got := b.priorityTarget(u); got != near {
		t.Fatalf("priority target = %v, want the adjacent enemy", got.PosVal())
	}
}

func TestPriorityTargetPrefersWeakReachableOverSturdyAdjacent(t *testing.T) {
	u := testUnit(botOwner, -2, 0, 10, 1, 3, ability.BasicMeleeAttack)
	sturdy := enemy(-1, 0, 20, 1)
	weak := enemy(1, 0, 8, 1) // three steps away: reachable
	b := testBot(u, sturdy, weak)

	if got := b.priorityTarget(u); got != weak {
		t.Fatalf("priority target = %v, want the weak reachable enemy", got.PosVal())
	}
}

func TestPriorityTargetCountsShield(t *testing.T) {
	u := testUnit(botOwner, -2, 0, 10, 1, 3, ability.BasicMeleeAttack)
	shielded := enemy(-1, 0, 5, 1)
	shielded.CurrentShield = 10
	plain := enemy(-2, 1, 8, 1)
	b := testBot(u, shielded, plain)

	if got := b.priorityTarget(u); got != plain {
		t.Fatalf("priority target = %v, want the unshielded enemy", got.PosVal())
	}
}

func TestPriorityTargetFollowsProvoker(t *testing.T) {
	u := testUnit(botOwner, -2, 0, 10, 1, 3, ability.BasicMeleeAttack)
	weak := enemy(-1, 0, 1, 1)
	provoker := enemy(3, 0, 20, 1)
	u.Statuses = map[status.Type]status.Value{
		status.Provoked: {Meta: map[string]any{"provoker": provoker.ID}},
	}
	b := testBot(u, weak, provoker)

	if got := b.priorityTarget(u); got != provoker {
		t.Fatalf("priority target = %v, want the provoker", got.PosVal())
	}
}

// A provoked unit hits its provoker where it stands, though it could walk
// to a kill elsewhere. Provoked comes over JSON, as in a real game, so the
// provoker's ID arrives as a string.
func TestProvokedUnitHitsProvokerWithoutMoving(t *testing.T) {
	u := testUnit(botOwner, -2, 0, 10, 1, 3, ability.BasicMeleeAttack)
	provoker := enemy(-1, 0, 20, 1)
	weak := enemy(1, 0, 1, 1) // a kill two steps away
	b := testBot(u, provoker, weak)

	provoked := status.Provoked
	data, err := json.Marshal([]game.ApplyState{{
		ToUnitID:      u.ID,
		AddStatus:     &provoked,
		AddStatusMeta: map[string]any{"provoker": provoker.ID},
	}})
	if err != nil {
		t.Fatal(err)
	}
	b.handleApplyState(data)

	act := b.simulateUnitTurn(u)
	if act == nil || act.useAbility == nil {
		t.Fatalf("action = %+v, want an attack", act)
	}
	if act.moveUnit != nil {
		t.Errorf("moved to %v, want to stay next to the provoker", *act.moveUnit)
	}
	if got := *act.useAbility.target; got != provoker.PosVal() {
		t.Errorf("attacked %v, want the provoker at %v", got, provoker.PosVal())
	}
}

func TestTurnKillsReachableEnemyBeforeBetterTarget(t *testing.T) {
	u := testUnit(botOwner, -2, 0, 10, 3, 3, ability.BasicMeleeAttack)
	tough := enemy(-1, 0, 4, 1)   // the best target, but survives a hit
	killable := enemy(1, 0, 3, 1) // three steps away, dies to one hit
	b := testBot(u, tough, killable)

	act := b.simulateUnitTurn(u)
	assertHits(t, act, ability.BasicMeleeAttack, killable)
}

func TestTurnAttacksReachableEnemyInsteadOfWalking(t *testing.T) {
	u := testUnit(botOwner, -2, 0, 10, 1, 1, ability.BasicMeleeAttack)
	adjacent := enemy(-1, 0, 30, 1)
	far := enemy(3, 0, 2, 1) // better target, out of reach
	b := testBot(u, adjacent, far)

	act := b.simulateUnitTurn(u)
	assertHits(t, act, ability.BasicMeleeAttack, adjacent)
	if act.moveUnit != nil {
		t.Fatalf("unit moved to %v, want it to attack in place", *act.moveUnit)
	}
}

func TestShieldBashStunsHardestHitter(t *testing.T) {
	u := testUnit(botOwner, -2, 0, 20, 1, 3, ability.BasicMeleeAttack, ability.ShieldBash)
	weak := enemy(-1, 0, 5, 2)
	hitter := enemy(0, 0, 15, 5)
	b := testBot(u, weak, hitter)

	act := b.simulateUnitTurn(u)
	assertHits(t, act, ability.ShieldBash, hitter)
}

func TestShieldBashSkipsEnemiesWeakerThanUnit(t *testing.T) {
	u := testUnit(botOwner, -2, 0, 20, 3, 3, ability.BasicMeleeAttack, ability.ShieldBash)
	e := enemy(-1, 0, 15, 2)
	b := testBot(u, e)

	act := b.simulateUnitTurn(u)
	assertHits(t, act, ability.BasicMeleeAttack, e)
}

func assertHits(t *testing.T, act *simAction, id ability.ID, target *game.Unit) {
	t.Helper()

	if act == nil || act.useAbility == nil {
		t.Fatalf("no ability used, want %s", id)
	}
	if act.useAbility.abilityID != id {
		t.Fatalf("used %s, want %s", act.useAbility.abilityID, id)
	}
	if *act.useAbility.target != target.PosVal() {
		t.Fatalf("hit %v, want %v", *act.useAbility.target, target.PosVal())
	}
}

func TestExecuteCountsExecutioner(t *testing.T) {
	u := testUnit(botOwner, -2, 0, 10, 3, 3, ability.BasicMeleeAttack)
	e := enemy(-1, 0, 10, 1)
	e.CurrentHP = 4 // wounded below half: 3 ATK + 1 kills
	b := testBot(u, e)

	if act := b.scenarioExecute(u); act != nil {
		t.Fatal("without Executioner 3 damage cannot kill 4 HP")
	}

	u.Abilities = append(u.Abilities, ability.Executioner)
	assertHits(t, b.scenarioExecute(u), ability.BasicMeleeAttack, e)
}

func TestExecuteCountsSteadyAimOnlyStandingStill(t *testing.T) {
	u := testUnit(botOwner, -2, 0, 10, 3, 2, ability.BasicRangeAttack, ability.SteadyAim)
	inRange := enemy(1, 0, 4, 1) // 3 cells: hit from where it stands
	b := testBot(u, inRange)

	assertHits(t, b.scenarioExecute(u), ability.BasicRangeAttack, inRange)

	far := testUnit(botOwner, -4, 2, 10, 3, 2, ability.BasicRangeAttack, ability.SteadyAim)
	target := enemy(1, 0, 4, 1) // must walk to reach it: no bonus
	b = testBot(far, target)
	if act := b.scenarioExecute(far); act != nil {
		t.Fatal("Steady Aim counted after a move")
	}
}

func TestVenomBladePrefersShieldedTarget(t *testing.T) {
	u := testUnit(botOwner, -2, 0, 10, 3, 3, ability.BasicMeleeAttack, ability.VenomBlade)
	weak := enemy(-1, 0, 6, 1)
	shielded := enemy(-2, 1, 12, 1)
	shielded.CurrentShield = 6
	b := testBot(u, weak, shielded)

	act := b.simulateUnitTurn(u)
	assertHits(t, act, ability.VenomBlade, shielded)
}

func TestDisruptGoesForTheHealer(t *testing.T) {
	u := testUnit(botOwner, -2, 0, 10, 1, 3, ability.BasicMeleeAttack, ability.Disrupt)
	brute := testUnit(oppOwner, 1, 0, 10, 4, 3, ability.BasicMeleeAttack, ability.PowerPush, ability.GangUp)
	healer := testUnit(oppOwner, 1, -1, 10, 1, 3, ability.BasicMagicAttack, ability.Heal)
	b := testBot(u, brute, healer)

	act := b.simulateUnitTurn(u)
	assertHits(t, act, ability.Disrupt, healer)
}

func TestHasteWhenNobodyIsInReach(t *testing.T) {
	u := testUnit(botOwner, -4, 2, 10, 1, 2, ability.BasicRangeAttack, ability.Haste)
	melee := testUnit(botOwner, -4, 3, 10, 3, 2, ability.BasicMeleeAttack)
	far := enemy(4, -2, 10, 1)
	b := testBot(u, melee, far)

	act := b.simulateUnitTurn(u)
	if act == nil || act.useAbility == nil || act.useAbility.abilityID != ability.Haste {
		t.Fatalf("want Haste, got %+v", act)
	}
	if act.moveUnit == nil {
		t.Fatal("want a step towards the enemy before Haste")
	}
	if *act.useAbility.target != melee.PosVal() {
		t.Fatalf("hasted %v, want the melee ally at %v", *act.useAbility.target, melee.PosVal())
	}
}

// The bot walks round units to get next to an ally: a cell it could reach
// only through a unit is not offered.
func TestAdjacentPositionGoesRoundUnits(t *testing.T) {
	u := testUnit(botOwner, 0, 0, 10, 1, 2, ability.BasicMeleeAttack)
	ally := testUnit(botOwner, 3, 0, 10, 1, 2, ability.BasicMeleeAttack)
	// (2, 0) is the only cell next to the ally 2 steps away, and the
	// straight walk there goes through (1, 0).
	b := testBot(u, ally, enemy(1, 0, 10, 1))

	if pos, ok := b.adjacentPosition(u, ally); ok {
		t.Fatalf("offered %v, which takes more than 2 steps round the enemy", pos)
	}

	u.CurrentMP = 3
	pos, ok := b.adjacentPosition(u, ally)
	if !ok {
		t.Fatal("no cell next to the ally with 3 MP")
	}
	if cost, ok := game.PathCost(u.PosVal(), pos, u.CurrentMP, *b.state.board); !ok || cost > 3 {
		t.Errorf("offered %v, a walk of %d (reachable %v)", pos, cost, ok)
	}
}
