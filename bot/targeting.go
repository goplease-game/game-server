package bot

import (
	"cmp"
	"slices"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
	"github.com/goplease-game/game-server/ds"
)

// Bonuses of the target score. The score counts in HP: a bonus point makes
// an enemy as tempting as one with a point less HP.
const (
	// scoreReachable: the unit's basic attack can hit the enemy this turn.
	scoreReachable = 6
	// scoreAdjacent: the enemy stands next to the unit, so no step is needed
	// and the enemy is already fighting it. Adds to scoreReachable.
	scoreAdjacent = 4
	// scoreNextToAlly: another of the bot's units stands next to the enemy
	// and can finish what this one starts.
	scoreNextToAlly = 2
	// scoreMarked: Hunter's Mark makes every hit on the enemy count more.
	scoreMarked = 3
)

// effectiveHP is the damage it takes to kill the unit: its HP and its shield.
func effectiveHP(u *game.Unit) int {
	return u.CurrentHP + u.CurrentShield
}

// targetScore tells how good a target enemy e is for unit u; higher is
// better. Weak enemies score high: every point of HP and shield costs a
// point. Enemies the unit can hit now, and above all its neighbours, get a
// bonus, and every step to the enemy costs a point.
func (b *Bot) targetScore(u, e *game.Unit) int {
	dist := u.PosVal().Distance(e.PosVal())
	score := -effectiveHP(e) - dist

	if atk := basicAttack(u); atk != nil && b.canReach(u, e, atk.Range) {
		score += scoreReachable
	}
	if dist <= 1 {
		score += scoreAdjacent
	}
	if b.nextToAlly(u, e) {
		score += scoreNextToAlly
	}
	if _, ok := e.Statuses[status.Marked]; ok {
		score += scoreMarked
	}

	return score
}

// rankedEnemies returns the living enemies of u, best target first. Equal
// scores go to the weaker enemy, then to the one that hits harder.
func (b *Bot) rankedEnemies(u *game.Unit) []*game.Unit {
	var enemies []*game.Unit
	scores := make(map[ds.ID]int)
	for _, e := range b.enemies(u) {
		if !e.Alive() || e.Pos == nil {
			continue
		}
		enemies = append(enemies, e)
		scores[e.ID] = b.targetScore(u, e)
	}

	slices.SortStableFunc(enemies, func(x, y *game.Unit) int {
		return cmp.Or(
			cmp.Compare(scores[y.ID], scores[x.ID]),
			cmp.Compare(effectiveHP(x), effectiveHP(y)),
			cmp.Compare(y.CurrentAtk, x.CurrentAtk),
		)
	})

	return enemies
}

// targets returns the enemies u may attack, best first. A provoked unit
// may only attack the unit that provoked it.
func (b *Bot) targets(u *game.Unit) []*game.Unit {
	if p := b.provoker(u); p != nil {
		return []*game.Unit{p}
	}

	return b.rankedEnemies(u)
}

// priorityTarget returns the enemy u should go for, or nil if there is none.
func (b *Bot) priorityTarget(u *game.Unit) *game.Unit {
	t := b.targets(u)
	if len(t) == 0 {
		return nil
	}

	return t[0]
}

// provoker returns the living unit that provoked u, or nil.
func (b *Bot) provoker(u *game.Unit) *game.Unit {
	st, ok := u.Statuses[status.Provoked]
	if !ok || st.Meta == nil {
		return nil
	}

	var id ds.ID
	switch v := st.Meta["provoker"].(type) {
	case ds.ID:
		id = v
	case string: // the status came over JSON, so the ID is a string
		parsed, err := ds.ParseID(v)
		if err != nil {
			return nil
		}
		id = parsed
	default:
		return nil
	}

	p := b.unitByID(id)
	if p == nil || !p.Alive() || p.Pos == nil {
		return nil
	}

	return p
}

// nextToAlly reports whether a unit of u's side other than u stands next to e.
func (b *Bot) nextToAlly(u, e *game.Unit) bool {
	for _, a := range b.state.queue {
		if a.ID == u.ID || !a.IsAlly(u) || !a.Alive() || a.Pos == nil {
			continue
		}
		if a.PosVal().Distance(e.PosVal()) <= 1 {
			return true
		}
	}

	return false
}

// basicAttack returns u's basic attack, or nil if it has none.
func basicAttack(u *game.Unit) *ability.Ability {
	for _, id := range u.Abilities {
		if a := ability.ByID(id); a.IsBasicAttack() {
			return &a
		}
	}

	return nil
}

// own returns the ability by which u has base: base itself, or, in the adventure, the one
// made after it, at the level u has it. It is base if u has none.
func own(u *game.Unit, base ability.ID) ability.ID {
	for _, id := range u.Abilities {
		if id.Is(base) {
			return id
		}
	}

	return base
}

// ready reports whether u has ability base and it is off cooldown.
func ready(u *game.Unit, base ability.ID) bool {
	id := own(u, base)
	return u.HasAbility(id) && u.AbilityReady(id)
}

// strikesUnit reports whether the ability is aimed at a unit and deals damage
// there, so the bot can count on it to kill.
func strikesUnit(a ability.Ability) bool {
	if a.IsPassive || a.TargetMode == ability.TargetCorpses {
		return false
	}

	switch a.Activation {
	case ability.SelectEnemy, ability.SelectAnyUnit, ability.SelectAny:
		return true
	default:
		return false
	}
}

// scenarioExecute kills an enemy if u can: the best target it can kill, with
// the basic attack when that is enough, so cooldowns are kept.
func (b *Bot) scenarioExecute(u *game.Unit) *simAction {
	ids := slices.Clone(u.Abilities)
	slices.SortStableFunc(ids, func(x, y ability.ID) int {
		return cmp.Compare(killOrder(x), killOrder(y))
	})

	for _, e := range b.targets(u) {
		for _, id := range ids {
			ab := ability.ByID(id)
			if !u.AbilityReady(id) || !strikesUnit(ab) || ofAdventure(id) && id.Is(ability.Fireball) {
				continue
			}
			dmg := b.estimateAbilityDamage(u, id)
			if dmg <= 0 {
				continue
			}
			moveTo, targetPos, ok := findAbilityTarget(b, u, e, id)
			if !ok {
				continue
			}
			if dmg+bonusDamage(u, e, ab, moveTo) < effectiveHP(e) {
				continue
			}

			return b.simulateMoveAndUseAbility(u, moveTo, id, targetPos)
		}
	}

	return nil
}

// killOrder tells when to try to kill with ability id: the lower, the sooner. The basic
// attack goes before the rest, having no cooldown to spend; in the adventure, what gives
// another action for a kill goes before it.
func killOrder(id ability.ID) int {
	switch ab := ability.ByID(id); {
	case ofAdventure(id) && ab.Effect.AddAP > 0:
		return 0
	case ab.IsBasicAttack():
		return 1
	default:
		return 2 //nolint:mnd // the last
	}
}

// bonusDamage is the damage a hit of u on e with ab, struck from the cell
// from, gets on top of the ability's own: Hunter's Mark on e, and u's
// Executioner and Steady Aim.
func bonusDamage(u, e *game.Unit, ab ability.Ability, from game.HexCoord) int {
	bonus := 0
	if mark, ok := e.Statuses[status.Marked]; ok {
		bonus += mark.Value
	}
	if p, ok := u.Passive(ability.Executioner); ok && e.CurrentHP*2 <= e.BaseHP {
		bonus += p.Effect.BonusDamage
	}
	// The bot moves and strikes in one go, so standing still means from is
	// where the unit is.
	if p, ok := u.Passive(ability.SteadyAim); ok && ab.IsBasicAttack() && from == u.PosVal() {
		bonus += p.Effect.BonusDamage
	}

	return bonus
}

// scenarioAttackBestTarget hits the best enemy the basic attack can reach
// this turn. Hitting someone beats walking towards the priority target.
func (b *Bot) scenarioAttackBestTarget(u *game.Unit) *simAction {
	for _, e := range b.targets(u) {
		if act := b.simulateAttackTarget(u, e); act != nil {
			return act
		}
	}

	return nil
}
