package bot

import (
	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
)

// adventureScenarios are how the bot plays the abilities of the adventure that are worth
// using at other times than those of the arena they are made after: a party there is one
// to three heroes, and the foes do nothing but hit. The rest it plays as in the arena.
var adventureScenarios = map[ability.ID]scenario{
	ability.Fortify:     adventureFortify,
	ability.BattleCry:   adventureBattleCry,
	ability.Purify:      adventurePurify,
	ability.ShieldBash:  adventureShieldBash,
	ability.HuntersMark: adventureHuntersMark,
	ability.ShadowStep:  adventureShadowStep,

	ability.GrapplingHook: adventureGrapplingHook,
	ability.GangUp:        adventureGangUp,
	ability.HamstringShot: adventureHamstringShot,
	ability.PiercingShot:  adventurePiercingShot,
	// It is for a kill, see scenarioExecute, or else for a hard hit.
	ability.Eliminate: func(*Bot, *game.Unit) *simAction { return nil },
}

const (
	// foesClose is how near a foe has to be for the party to get ready for it.
	foesClose = 3
	// markHits is how many hits of the unit a foe has to stand to be worth a mark.
	markHits = 3
)

// ofAdventure reports whether id is an ability of the adventure's own.
func ofAdventure(id ability.ID) bool {
	ab := ability.ByID(id)
	return ab.Base != ability.Unknown && !ab.IsBasicAttack()
}

// scenarioOf returns how the bot plays the ability by which u has the one sc is for.
func scenarioOf(u *game.Unit, sc abilityScenario) scenario {
	if play, ok := adventureScenarios[sc.ability]; ok && ofAdventure(own(u, sc.ability)) {
		return play
	}

	return sc.play
}

// canHit reports whether u can hit any enemy with its basic attack this turn.
func (b *Bot) canHit(u *game.Unit) bool {
	atk := basicAttack(u)
	if atk == nil {
		return false
	}
	for _, e := range b.targets(u) {
		if b.canReach(u, e, atk.Range) {
			return true
		}
	}

	return false
}

// foeWithin reports whether an enemy of u is n cells from it or nearer.
func (b *Bot) foeWithin(u *game.Unit, n int) bool {
	for _, e := range b.enemies(u) {
		if e.Alive() && e.Pos != nil && u.PosVal().Distance(e.PosVal()) <= n {
			return true
		}
	}

	return false
}

// basicDamage is what u's basic attack deals.
func (b *Bot) basicDamage(u *game.Unit) int {
	atk := basicAttack(u)
	if atk == nil {
		return 0
	}

	return b.estimateAbilityDamage(u, atk.ID)
}

// aidParty uses id, which works on u and those round it, once a foe is near: where it
// covers an ally too, or, with nobody to hit, for u alone.
func aidParty(b *Bot, u *game.Unit, id ability.ID) *simAction {
	if !u.AbilityReady(id) || !b.foeWithin(u, foesClose) {
		return nil
	}
	at, allies := findBestPositionForAOE(b, u, ability.ByID(id).AreaRadius, countAlliesInRadius)
	if allies == 0 && b.canHit(u) {
		return nil
	}

	return b.simulateMoveAndUseAbility(u, at, id, at)
}

func adventureFortify(b *Bot, u *game.Unit) *simAction {
	return aidParty(b, u, own(u, ability.Fortify))
}

func adventureBattleCry(b *Bot, u *game.Unit) *simAction {
	return aidParty(b, u, own(u, ability.BattleCry))
}

// adventurePurify cleanses as in the arena, and heals: one at half their HP or lower.
func adventurePurify(b *Bot, u *game.Unit) *simAction {
	if act := scenarioPurify(b, u); act != nil {
		return act
	}
	id := own(u, ability.Purify)
	if !u.AbilityReady(id) {
		return nil
	}
	ab := ability.ByID(id)
	target := b.mostWoundedAllyInRange(u, ab.Range)
	if target == nil || target.CurrentHP*2 > target.BaseHP || target.BaseHP-target.CurrentHP < ab.Effect.HealHP {
		return nil
	}

	return b.simulateUseAbility(u, id, target.PosVal())
}

// adventureShieldBash stuns the foe that hits the hardest if that, with what the bash
// deals, is more than u's own hit.
func adventureShieldBash(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.ShieldBash)
	if !u.AbilityReady(id) {
		return nil
	}
	ab := ability.ByID(id)
	var threat *game.Unit
	for _, e := range b.targets(u) {
		if e.HasStatus(status.Stunned) || e.CurrentAtk+ab.Effect.DealDamage <= b.basicDamage(u) {
			continue
		}
		if (threat == nil || e.CurrentAtk > threat.CurrentAtk) && b.canReach(u, e, ab.Range) {
			threat = e
		}
	}
	if threat == nil {
		return nil
	}
	from, _ := b.findAttackPosition(u, threat, ab.Range)

	return b.simulateMoveAndUseAbility(u, from, id, threat.PosVal())
}

// adventureHuntersMark marks a foe that is to take many hits yet, or anyone if there is
// nobody to hit.
func adventureHuntersMark(b *Bot, u *game.Unit) *simAction {
	target := b.priorityTarget(u)
	if target == nil || b.canHit(u) && effectiveHP(target) < markHits*b.basicDamage(u) {
		return nil
	}

	return scenarioHuntersMark(b, u)
}

// adventureShadowStep gets a hero who fights hand to hand to a foe out of their reach.
func adventureShadowStep(b *Bot, u *game.Unit) *simAction {
	if !isMelee(u) || b.canHit(u) {
		return nil
	}

	return scenarioShadowStep(b, u)
}

// standing returns the cells u can use an ability from this turn, its own first.
func (b *Bot) standing(u *game.Unit) []game.HexCoord {
	cells := []game.HexCoord{u.PosVal()}
	for _, c := range game.ReachableCells(u.PosVal(), u.CurrentMP, *b.state.board) {
		if c != u.PosVal() && b.unitAt(c) == nil {
			cells = append(cells, c)
		}
	}

	return cells
}

// adventureGrapplingHook pulls a foe u cannot get to up to itself or to a friend who
// fights hand to hand.
func adventureGrapplingHook(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.GrapplingHook)
	if !u.AbilityReady(id) || b.canHit(u) {
		return nil
	}
	ab := ability.ByID(id)
	for _, e := range b.targets(u) {
		from, ok := b.findAttackPosition(u, e, ab.Range)
		if !ok {
			continue
		}
		dest := b.state.board.PullDestination(e.PosVal(), from, ab.Effect.Pull)
		if dest == e.PosVal() || !(isMelee(u) && dest.Distance(from) <= 1) && !b.meleeAllyNextTo(u, dest) {
			continue
		}

		return b.simulateMoveAndUseAbility(u, from, id, e.PosVal())
	}

	return nil
}

// adventureGangUp strikes a foe that has a friend of u on the other side, if u can get
// opposite them.
func adventureGangUp(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.GangUp)
	if !u.AbilityReady(id) || u.CurrentAtk+ability.ByID(id).Effect.BonusDamage <= b.basicDamage(u) {
		return nil
	}
	cells := b.standing(u)
	for _, e := range b.targets(u) {
		for _, from := range cells {
			if !b.canAim(from, e.PosVal(), 1) {
				continue
			}
			a := b.unitAt(from.Opposite(e.PosVal()))
			if a != nil && a.ID != u.ID && a.Alive() && a.IsAlly(u) {
				return b.simulateMoveAndUseAbility(u, from, id, e.PosVal())
			}
		}
	}

	return nil
}

// adventureHamstringShot stops a foe who fights hand to hand before it gets to anyone.
func adventureHamstringShot(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.HamstringShot)
	if !u.AbilityReady(id) {
		return nil
	}
	ab := ability.ByID(id)
	for _, e := range b.targets(u) {
		if !isMelee(e) || e.HasStatus(status.Hamstrung) || b.nextToAlly(u, e) || u.PosVal().Distance(e.PosVal()) <= 1 {
			continue
		}
		if from, ok := b.findAttackPosition(u, e, ab.Range); ok && from.Distance(e.PosVal()) > 1 {
			return b.simulateMoveAndUseAbility(u, from, id, e.PosVal())
		}
	}

	return nil
}

// adventurePiercingShot shoots along the line on which it does the most damage, if that is
// more than u's basic attack does.
func adventurePiercingShot(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.PiercingShot)
	if !u.AbilityReady(id) {
		return nil
	}
	ab := ability.ByID(id)
	best := 0
	if b.canHit(u) {
		best = b.basicDamage(u)
	}
	targets := b.targets(u)
	var from, at game.HexCoord
	found := false
	for _, c := range b.standing(u) {
		for _, e := range targets {
			if !b.canAim(c, e.PosVal(), ab.AreaRadius) {
				continue
			}
			sum := 0
			for _, hit := range b.state.board.Cells.Line(c, e.PosVal(), ab.AreaRadius) {
				if t := hit.Unit; t != nil && t.Alive() && t.IsEnemy(u) {
					sum += min(ab.Effect.DealDamage, effectiveHP(t))
				}
			}
			if sum > best {
				best, from, at, found = sum, c, e.PosVal(), true
			}
		}
	}
	if !found {
		return nil
	}

	return b.simulateMoveAndUseAbility(u, from, id, at)
}

// scenarioHardHit hits with an ability of the adventure that deals more than u's basic
// attack does, or reaches a foe that one does not.
func (b *Bot) scenarioHardHit(u *game.Unit) *simAction {
	least := 0
	if b.canHit(u) {
		least = b.basicDamage(u)
	}
	var best ability.Ability
	var target *game.Unit
	for _, id := range u.Abilities {
		ab := ability.ByID(id)
		if !ofAdventure(id) || !strikesUnit(ab) || !u.AbilityReady(id) || ab.Effect.DealDamage <= least {
			continue
		}
		for _, e := range b.targets(u) {
			if b.canReach(u, e, ab.Range) {
				best, target, least = ab, e, ab.Effect.DealDamage
				break
			}
		}
	}
	if target == nil {
		return nil
	}
	from, _ := b.findAttackPosition(u, target, best.Range)

	return b.simulateMoveAndUseAbility(u, from, best.ID, target.PosVal())
}
