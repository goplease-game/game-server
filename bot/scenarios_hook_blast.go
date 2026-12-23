package bot

import (
	"cmp"
	"slices"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
)

// scenarioCorpseExplosion blows up the corpse with the most enemies next to
// it. One enemy is enough only when the blast hits harder than the unit's
// own attack: otherwise the unit is better off hitting.
func scenarioCorpseExplosion(b *Bot, u *game.Unit) *simAction {
	if !u.AbilityReady(ability.CorpseExplosion) {
		return nil
	}

	ab := ability.ByID(ability.CorpseExplosion)

	var corpse *game.Unit
	var from game.HexCoord
	best := 0
	for _, c := range b.state.board.Cells {
		if c.Unit == nil || !c.Unit.IsDead {
			continue
		}
		n := countEnemiesInRangeFrom(b, c.Unit.PosVal(), u, ab.AreaRadius)
		if n <= best {
			continue
		}
		pos, ok := b.findAttackPosition(u, c.Unit, ab.Range)
		if !ok {
			continue
		}
		corpse, from, best = c.Unit, pos, n
	}

	if corpse == nil || (best < 2 && ab.Effect.DealDamage <= u.CurrentAtk) {
		return nil
	}

	return b.simulateMoveAndUseAbility(u, from, ability.CorpseExplosion, corpse.PosVal())
}

// scenarioHookRescue pulls a wounded ally away from the enemies next to it,
// the most wounded first. The ally must end up with no enemy next to it.
func scenarioHookRescue(b *Bot, u *game.Unit) *simAction {
	if !u.AbilityReady(ability.GrapplingHook) {
		return nil
	}

	ab := ability.ByID(ability.GrapplingHook)
	for _, a := range b.mostWoundedFirst(b.alliesInRange(u, ab.Range)) {
		if a.ID == u.ID || a.CurrentHP*2 > a.BaseHP || !b.nextToEnemy(a, a.PosVal()) {
			continue
		}
		dest := b.state.board.PullDestination(a.PosVal(), u.PosVal(), ab.Effect.Pull)
		if dest == a.PosVal() || b.nextToEnemy(a, dest) {
			continue
		}

		return b.simulateUseAbility(u, ability.GrapplingHook, a.PosVal())
	}

	return nil
}

// scenarioHookIntoMelee pulls the best enemy in range next to one of the
// bot's melee units, so they can hit it on their turn. Enemies already next
// to an ally are left where they are.
func scenarioHookIntoMelee(b *Bot, u *game.Unit) *simAction {
	if !u.AbilityReady(ability.GrapplingHook) {
		return nil
	}

	ab := ability.ByID(ability.GrapplingHook)
	for _, e := range b.targets(u) {
		if !b.canAim(u.PosVal(), e.PosVal(), ab.Range) || b.nextToAlly(u, e) {
			continue
		}
		dest := b.state.board.PullDestination(e.PosVal(), u.PosVal(), ab.Effect.Pull)
		if dest == e.PosVal() || !b.meleeAllyNextTo(u, dest) {
			continue
		}

		return b.simulateUseAbility(u, ability.GrapplingHook, e.PosVal())
	}

	return nil
}

// nextToEnemy reports whether an enemy of u stands next to pos.
func (b *Bot) nextToEnemy(u *game.Unit, pos game.HexCoord) bool {
	for _, e := range b.enemies(u) {
		if e.Alive() && e.Pos != nil && e.PosVal().Distance(pos) <= 1 {
			return true
		}
	}

	return false
}

// meleeAllyNextTo reports whether one of u's melee allies, u aside,
// stands next to pos.
func (b *Bot) meleeAllyNextTo(u *game.Unit, pos game.HexCoord) bool {
	for _, a := range b.state.queue {
		if a.ID == u.ID || !a.IsAlly(u) || !a.Alive() || a.Pos == nil {
			continue
		}
		if isMelee(a) && a.PosVal().Distance(pos) <= 1 {
			return true
		}
	}

	return false
}

// mostWoundedFirst sorts units by effective HP, the lowest first.
func (b *Bot) mostWoundedFirst(units []*game.Unit) []*game.Unit {
	slices.SortStableFunc(units, func(x, y *game.Unit) int {
		return cmp.Compare(effectiveHP(x), effectiveHP(y))
	})

	return units
}

// scenarioFireball throws a fireball, from where the unit stands, at the
// cell where it does the most damage to enemies minus the damage to its own
// side, the unit included. It throws only when that beats the unit's basic
// attack and kills no ally.
func scenarioFireball(b *Bot, u *game.Unit) *simAction {
	if !u.AbilityReady(ability.Fireball) {
		return nil
	}

	ab := ability.ByID(ability.Fireball)

	var best *game.HexCoord
	bestScore := u.CurrentAtk
	for center := range b.state.board.Cells {
		if !b.canAim(u.PosVal(), center, ab.Range) {
			continue
		}
		score, ok := b.fireballScore(u, center, ab.AreaRadius)
		if ok && score > bestScore {
			best, bestScore = &center, score
		}
	}

	if best == nil {
		return nil
	}

	return b.simulateUseAbility(u, ability.Fireball, *best)
}

// fireballScore is the damage u's fireball at center does to enemies minus
// the damage to u's side. ok is false when it would kill one of u's units.
func (b *Bot) fireballScore(u *game.Unit, center game.HexCoord, radius int) (score int, ok bool) {
	splash := max(1, u.CurrentAtk/2)
	for _, c := range b.state.board.Cells.InRangeHavingUnit(center, radius) {
		t := c.Unit
		if !t.Alive() {
			continue
		}
		dmg := splash
		if t.PosVal() == center {
			dmg = u.CurrentAtk
		}
		if t.IsEnemy(u) {
			score += min(dmg, effectiveHP(t))
			continue
		}
		if dmg >= t.CurrentHP+t.CurrentShield {
			return 0, false
		}
		score -= dmg
	}

	return score, true
}
