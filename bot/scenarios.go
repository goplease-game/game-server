package bot

import (
	"cmp"
	"math"
	"slices"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
)

type scenario func(b *Bot, u *game.Unit) *simAction

// abilityScenario is how the bot plays one ability. It runs only for a unit
// that has the ability.
type abilityScenario struct {
	ability ability.ID
	play    scenario
}

// abilityScenarios are tried in this order; the first that finds something
// worth doing makes the unit's turn. Support goes first, then control, then
// damage, so a unit keeps its allies alive before it hits.
// They look at abilities, stats and statuses only, never at who a unit is:
// the opponent can bring any party.
var abilityScenarios = []abilityScenario{
	// Support.
	{ability.Heal, scenarioHeal},
	{ability.Equalize, scenarioEqualize},
	{ability.Purify, scenarioPurify},
	{ability.GrapplingHook, scenarioHookRescue},

	// Control.
	{ability.ShieldBash, scenarioShieldBash},
	{ability.Fortify, scenarioFortify},
	{ability.Provoke, scenarioProvokeDefendWeakAllies},
	{ability.Provoke, scenarioProvoke},
	{ability.BattleCry, scenarioBattleCry},
	{ability.Purge, scenarioPurge},
	{ability.Disrupt, scenarioDisrupt},
	{ability.GrapplingHook, scenarioHookIntoMelee},
	// {ability.Translocation, scenarioTranslocationRescueAlly},

	// Damage.
	{ability.IdolihuSpin, scenarioIdolihuSpin},
	{ability.CorpseExplosion, scenarioCorpseExplosion},
	{ability.Fireball, scenarioFireball},
	{ability.PowerPush, scenarioPowerPush},
	{ability.ShadowStep, scenarioShadowStep},
	{ability.Eliminate, scenarioStrike(ability.Eliminate)},
	{ability.GangUp, scenarioStrike(ability.GangUp)},
	{ability.HuntersMark, scenarioHuntersMark},
	{ability.HamstringShot, scenarioStrike(ability.HamstringShot)},
	{ability.PiercingShot, scenarioStrike(ability.PiercingShot)},
	{ability.VenomBlade, scenarioVenomBlade},

	// Positioning.
	{ability.Haste, scenarioHaste},
	{ability.FocusField, scenarioMoveToAlly},
}

// disruptWorthy are the abilities that make an enemy worth disrupting on
// their own: they undo the bot's damage.
var disruptWorthy = []ability.ID{ability.Heal, ability.Equalize, ability.Purify, ability.Fortify}

// readyActives counts e's active abilities, other than its basic attack,
// that are off cooldown, and tells whether one of them is disruptWorthy.
func readyActives(e *game.Unit) (count int, worthy bool) {
	for _, id := range e.Abilities {
		ab := ability.ByID(id)
		if ab.IsPassive || ab.IsBasicAttack() || !e.AbilityReady(id) {
			continue
		}
		count++
		worthy = worthy || slices.ContainsFunc(disruptWorthy, id.Is)
	}

	return count, worthy
}

// scenarioDisrupt disrupts the enemy with the most ready abilities, when it
// has a healing or shielding one ready or at least two ready abilities.
// Enemies disrupted already are left alone.
func scenarioDisrupt(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.Disrupt)
	if !u.AbilityReady(id) {
		return nil
	}

	var target *game.Unit
	best := 0
	for _, e := range b.rankedEnemies(u) {
		if _, disrupted := e.Statuses[status.Disrupted]; disrupted {
			continue
		}
		count, worthy := readyActives(e)
		if count < 2 && !worthy {
			continue
		}
		if worthy {
			count += len(e.Abilities) // a healer or shielder comes first
		}
		if count <= best {
			continue
		}
		if _, _, ok := findAbilityTarget(b, u, e, id); ok {
			target, best = e, count
		}
	}

	if target == nil {
		return nil
	}

	moveTo, targetPos, _ := findAbilityTarget(b, u, target, id)

	return b.simulateMoveAndUseAbility(u, moveTo, id, targetPos)
}

// scenarioVenomBlade poisons the best target, a shielded one first: the
// poison goes past the shield. It does not poison a target whose poison is
// as strong already.
func scenarioVenomBlade(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.VenomBlade)
	if !u.AbilityReady(id) {
		return nil
	}

	var target *game.Unit
	for _, e := range b.targets(u) {
		if p, ok := e.Statuses[status.Poisoned]; ok && p.Duration >= u.CurrentAtk {
			continue
		}
		if _, _, ok := findAbilityTarget(b, u, e, id); !ok {
			continue
		}
		if target == nil || (e.CurrentShield > 0 && target.CurrentShield == 0) {
			target = e
		}
	}

	if target == nil {
		return nil
	}

	moveTo, targetPos, _ := findAbilityTarget(b, u, target, id)

	return b.simulateMoveAndUseAbility(u, moveTo, id, targetPos)
}

// scenarioHaste walks towards the priority target, then hastes the unit or
// an ally in range, melee units first. It runs only when the unit has nobody
// to hit this turn: an attack is worth more.
func scenarioHaste(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.Haste)
	if !u.AbilityReady(id) {
		return nil
	}

	if atk := basicAttack(u); atk != nil {
		for _, e := range b.targets(u) {
			if b.canReach(u, e, atk.Range) {
				return nil
			}
		}
	}

	// Walk first (it moves u in the bot's state), then pick from where u ends.
	from := u.PosVal()
	act := b.scenarioMoveTowardsPriorityTarget(u)
	if act == nil {
		act = &simAction{}
	}

	hasteRange := ability.ByID(id).Range
	candidates := append(b.alliesInRange(u, hasteRange), u)

	var target *game.Unit
	for _, a := range candidates {
		if _, hasted := a.Statuses[status.Hasted]; hasted {
			continue
		}
		if target == nil || (isMelee(a) && !isMelee(target)) {
			target = a
		}
	}

	if target == nil {
		if act.moveUnit != nil {
			b.placeUnitAt(u, from) // nobody to haste: let the fallback decide
		}
		return nil
	}

	pos := target.PosVal()
	act.useAbility = &useAbilityAction{abilityID: id, target: &pos}

	return act
}

// isMelee reports whether u's basic attack is a melee one.
func isMelee(u *game.Unit) bool {
	atk := basicAttack(u)
	return atk != nil && atk.Range <= 1
}

func (b *Bot) scenarioMoveTowardsPriorityTarget(u *game.Unit) *simAction {
	target := b.priorityTarget(u)
	if target == nil {
		return b.simulateMove(u)
	}

	return b.simulateMoveTowards(u, target.PosVal())
}

func (b *Bot) simulateMove(u *game.Unit) *simAction {
	cell := b.randomReachableCell(u)
	if cell == nil {
		return nil
	}

	b.placeUnitAt(u, *cell)

	return &simAction{
		moveUnit: cell,
	}
}

func (b *Bot) simulateAttackTarget(u *game.Unit, target *game.Unit) *simAction {
	basic := basicAttack(u)
	if basic == nil {
		return nil
	}

	moveTo, targetPos, ok := findAbilityTarget(b, u, target, basic.ID)
	if !ok {
		return nil
	}

	act := &simAction{
		useAbility: &useAbilityAction{
			abilityID: basic.ID,
			target:    &targetPos,
		},
	}
	if moveTo != u.PosVal() {
		act.moveUnit = &moveTo
	}

	return act
}

// scenarioStrike uses the ability on the priority target when it can reach it.
func scenarioStrike(base ability.ID) scenario {
	return func(b *Bot, u *game.Unit) *simAction {
		id := own(u, base)
		if !u.AbilityReady(id) {
			return nil
		}

		target := b.priorityTarget(u)
		if target == nil {
			return nil
		}

		moveTo, targetPos, ok := findAbilityTarget(b, u, target, id)
		if !ok {
			return nil
		}

		return b.simulateMoveAndUseAbility(u, moveTo, id, targetPos)
	}
}

// weakAllies returns u's other living units with less base HP than u,
// the lowest HP first: the ones a sturdier unit should cover.
func (b *Bot) weakAllies(u *game.Unit) []*game.Unit {
	var weak []*game.Unit
	for _, a := range b.state.queue {
		if a.ID == u.ID || !a.IsAlly(u) || !a.Alive() || a.Pos == nil {
			continue
		}
		if a.BaseHP < u.BaseHP {
			weak = append(weak, a)
		}
	}

	slices.SortStableFunc(weak, func(x, y *game.Unit) int {
		return cmp.Compare(effectiveHP(x), effectiveHP(y))
	})

	return weak
}

// =============================================================================
// Control
// =============================================================================

// scenarioProvokeDefendWeakAllies uses Provoke when an enemy stands next to
// an ally with less base HP than the unit, to draw the attacks away from it.
// The most wounded ally is covered first.
func scenarioProvokeDefendWeakAllies(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.Provoke)
	if !u.AbilityReady(id) {
		return nil
	}

	provokeRange := ability.ByID(id).Range
	for _, ally := range b.weakAllies(u) {
		for _, enemy := range b.rankedEnemies(u) {
			if ally.PosVal().Distance(enemy.PosVal()) > 1 {
				continue
			}
			moveTo, ok := b.findAttackPosition(u, enemy, provokeRange)
			if !ok {
				continue
			}
			_, targetPos, ok := findAbilityTarget(b, u, enemy, id)
			if !ok {
				continue
			}

			return b.simulateMoveAndUseAbility(u, moveTo, id, targetPos)
		}
	}

	return nil
}

// scenarioFortify activates Fortify if the unit can reach a position
// where the ability covers 3 or more allies.
func scenarioFortify(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.Fortify)
	if !u.AbilityReady(id) {
		return nil
	}

	fortifyRadius := ability.ByID(id).AreaRadius
	bestPos, allyCount := findBestPositionForAOE(b, u, fortifyRadius, countAlliesInRadius)
	if allyCount < 3 {
		return nil
	}

	return b.simulateMoveAndUseAbility(u, bestPos, id, bestPos)
}

// scenarioShieldBash stuns the hardest-hitting enemy the unit can reach,
// when that enemy hits harder than the unit itself: taking its turn away is
// worth more than the unit's own hit. Stunned enemies are left alone.
func scenarioShieldBash(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.ShieldBash)
	if !u.AbilityReady(id) {
		return nil
	}

	bashRange := ability.ByID(id).Range

	var threat *game.Unit
	var from game.HexCoord
	for _, e := range b.targets(u) {
		if _, stunned := e.Statuses[status.Stunned]; stunned {
			continue
		}
		if e.CurrentAtk <= u.CurrentAtk {
			continue
		}
		pos, ok := b.findAttackPosition(u, e, bashRange)
		if !ok {
			continue
		}
		// Targets come best first, so an equal ATK keeps the better target.
		if threat == nil || e.CurrentAtk > threat.CurrentAtk {
			threat, from = e, pos
		}
	}

	if threat == nil {
		return nil
	}

	return b.simulateMoveAndUseAbility(u, from, id, threat.PosVal())
}

// scenarioProvoke uses Provoke when the priority target is unreachable,
// other abilities are on cooldown, and the ability hits at least one enemy.
func scenarioProvoke(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.Provoke)
	if !u.AbilityReady(id) {
		return nil
	}

	target := b.priorityTarget(u)
	if atk := basicAttack(u); target != nil && atk != nil && b.canReach(u, target, atk.Range) {
		return nil
	}

	// Only use Provoke as a last resort when other abilities are unavailable.
	if ready(u, ability.Fortify) || ready(u, ability.ShieldBash) {
		return nil
	}

	provokeRange := ability.ByID(id).Range
	enemy := findClosestReachableEnemy(b, u, provokeRange)
	if enemy == nil {
		return nil
	}

	moveTo, targetPos, ok := findAbilityTarget(b, u, enemy, id)
	if !ok {
		return nil
	}

	return b.simulateMoveAndUseAbility(u, moveTo, id, targetPos)
}

// scenarioBattleCry uses Battle Cry if an enemy is within 2 cells
// and at least two allies are affected by the AoE.
func scenarioBattleCry(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.BattleCry)
	if !u.AbilityReady(id) {
		return nil
	}

	enemyClose := false
	for _, enemy := range b.enemies(u) {
		if u.PosVal().Distance(enemy.PosVal()) <= 2 {
			enemyClose = true
			break
		}
	}

	if !enemyClose {
		return nil
	}

	battleCryRadius := ability.ByID(id).AreaRadius
	bestPos, allyCount := findBestPositionForAOE(b, u, battleCryRadius, countAlliesInRadius)

	if allyCount < 2 {
		return nil
	}

	return b.simulateMoveAndUseAbility(u, bestPos, id, bestPos)
}

// scenarioPurge uses Purge to cleanse Rallied or Temporal Anchor from the
// best enemy target that has one.
func scenarioPurge(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.Purge)
	if !u.AbilityReady(id) {
		return nil
	}

	purgeRange := ability.ByID(id).Range

	var target *game.Unit
	for _, e := range b.rankedEnemies(u) {
		_, hasRallied := e.Statuses[status.Rallied]
		_, hasAnchor := e.Statuses[status.TemporalAnchor]

		if (hasRallied || hasAnchor) && u.PosVal().Distance(e.PosVal()) <= u.CurrentMP+purgeRange {
			target = e
			break
		}
	}

	if target == nil {
		return nil
	}

	moveTo, targetPos, ok := findAbilityTarget(b, u, target, id)
	if !ok {
		return nil
	}

	return b.simulateMoveAndUseAbility(u, moveTo, id, targetPos)
}

// scenarioTranslocationRescueAlly swaps the most wounded ally that an enemy
// stands next to with the unit itself, to pull it to safety.
func scenarioTranslocationRescueAlly(b *Bot, u *game.Unit) *simAction {
	if !u.AbilityReady(ability.Translocation) {
		return nil
	}

	transRange := ability.ByID(ability.Translocation).Range

	var allies []*game.Unit
	for _, a := range b.state.queue {
		if a.ID != u.ID && a.IsAlly(u) && a.Alive() && a.Pos != nil {
			allies = append(allies, a)
		}
	}
	slices.SortStableFunc(allies, func(x, y *game.Unit) int {
		return cmp.Compare(effectiveHP(x), effectiveHP(y))
	})

	for _, ally := range allies {
		if !b.canAim(u.PosVal(), ally.PosVal(), transRange) {
			continue
		}
		for _, enemy := range b.enemies(u) {
			if enemy.PosVal().Distance(ally.PosVal()) <= 1 {
				return b.simulateMoveAndUseAbility(u, u.PosVal(), ability.Translocation, ally.PosVal())
			}
		}
	}

	return nil
}

// =============================================================================
// Damage
// =============================================================================

// scenarioPowerPush uses Power Push on the priority target only when it
// cannot be pushed (a wall, the board edge or a unit behind it): only then
// does it deal its bonus damage.
func scenarioPowerPush(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.PowerPush)
	if !u.AbilityReady(id) {
		return nil
	}

	target := b.priorityTarget(u)
	if target == nil {
		return nil
	}

	moveTo, ok := b.findAttackPosition(u, target, ability.ByID(id).Range)
	if !ok {
		return nil
	}

	// The push goes away from the cell the unit pushes from.
	pushDest := moveTo.Opposite(target.PosVal())
	cell, exists := b.state.board.Cells[pushDest]
	blocked := !exists || (cell.Unit != nil)
	if !blocked {
		return nil // save the cooldown: a plain push is not worth it
	}

	return b.simulateMoveAndUseAbility(u, moveTo, id, target.PosVal())
}

// scenarioIdolihuSpin uses IDOLIHU! Spin when the priority target
// falls within the spin's area of effect and at least 2 enemies are in range.
// With only one target, a basic attack is preferred to avoid wasting the cooldown.
func scenarioIdolihuSpin(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.IdolihuSpin)
	if !u.AbilityReady(id) {
		return nil
	}

	target := b.priorityTarget(u)
	if target == nil {
		return nil
	}

	spinRadius := ability.ByID(id).AreaRadius
	moveTo, ok := b.findAttackPosition(u, target, spinRadius)
	if !ok {
		return nil
	}

	// Count enemies around the cell the unit will spin from, not where it stands.
	if countEnemiesInRangeFrom(b, moveTo, u, spinRadius) < 2 {
		return nil
	}

	return b.simulateMoveAndUseAbility(u, moveTo, id, moveTo)
}

// scenarioHuntersMark marks the priority target unless it is marked already.
func scenarioHuntersMark(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.HuntersMark)
	if !u.AbilityReady(id) {
		return nil
	}

	target := b.priorityTarget(u)
	if target == nil {
		return nil
	}
	if _, marked := target.Statuses[status.Marked]; marked {
		return nil
	}

	moveTo, targetPos, ok := findAbilityTarget(b, u, target, id)
	if !ok {
		return nil
	}

	return b.simulateMoveAndUseAbility(u, moveTo, id, targetPos)
}

// scenarioShadowStep teleports next to the priority target whenever
// Shadow Step is ready.
func scenarioShadowStep(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.ShadowStep)
	if !u.AbilityReady(id) {
		return nil
	}

	target := b.priorityTarget(u)
	if target == nil {
		return nil
	}

	shadowStepRange := ability.ByID(id).Range
	dest, ok := b.findFreeCellAdjacentTo(u, target, shadowStepRange)
	if !ok {
		return nil
	}

	// The teleport starts from where the unit stands.
	return b.simulateMoveAndUseAbility(u, u.PosVal(), id, dest)
}

// =============================================================================
// Positioning
// =============================================================================

// scenarioMoveToAlly moves the unit next to the nearest ally to switch on
// Focus Field, and has it hit from there if it can. Skipped if an ally is
// in the field already, or if the move would put the priority target out of
// reach of the basic attack.
func scenarioMoveToAlly(b *Bot, u *game.Unit) *simAction {
	target := b.priorityTarget(u)
	atk := basicAttack(u)

	ptReachableBefore := target != nil && atk != nil && b.canReach(u, target, atk.Range)

	ally := b.closestAlly(u)
	if ally == nil || u.PosVal().Distance(ally.PosVal()) <= ability.ByID(own(u, ability.FocusField)).Range {
		return nil
	}

	moveTo, ok := b.adjacentPosition(u, ally)
	if !ok {
		return nil
	}

	if ptReachableBefore && !b.canAim(moveTo, target.PosVal(), atk.Range) {
		return nil
	}

	if ptReachableBefore {
		return b.simulateMoveAndUseAbility(u, moveTo, atk.ID, target.PosVal())
	}

	b.placeUnitAt(u, moveTo)

	return &simAction{
		moveUnit: &moveTo,
	}
}

// =============================================================================
// Support
// =============================================================================

// scenarioEqualize uses Equalize when it would benefit the most wounded ally
// more than a regular Heal would (i.e. average HP in range > wounded HP + healAmount).
func scenarioEqualize(b *Bot, u *game.Unit) *simAction {
	if !u.AbilityReady(ability.Equalize) {
		return nil
	}

	equalizeRadius := ability.ByID(ability.Equalize).AreaRadius
	allies := append(b.alliesInRange(u, equalizeRadius), u)
	if len(allies) < 2 {
		return nil
	}

	var sumHP, minHP int
	minHP = math.MaxInt
	for _, a := range allies {
		sumHP += a.CurrentHP
		if a.CurrentHP < minHP {
			minHP = a.CurrentHP
		}
	}

	avg := sumHP / len(allies)
	healGain := avg - minHP

	// Only use Equalize if it heals the worst-off ally more than a regular Heal.
	if healGain <= ability.ByID(ability.Heal).Effect.HealHP {
		return nil
	}

	return b.simulateUseAbility(u, ability.Equalize, u.PosVal())
}

// scenarioHeal heals the most wounded ally (or self) within range.
// Skipped if all friendly units are at full HP.
func scenarioHeal(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.Heal)
	if !u.AbilityReady(id) {
		return nil
	}

	healRange := ability.ByID(id).Range
	target := b.mostWoundedAllyInRange(u, healRange)
	if target == nil {
		return nil
	}

	return b.simulateUseAbility(u, id, target.PosVal())
}

// scenarioPurify prioritizes cleansing Hunter's Mark from teammates.
func scenarioPurify(b *Bot, u *game.Unit) *simAction {
	id := own(u, ability.Purify)
	if !u.AbilityReady(id) {
		return nil
	}

	purifyRange := ability.ByID(id).Range
	candidates := append(b.alliesInRange(u, purifyRange), u)

	var target *game.Unit
	for _, ally := range candidates {
		if _, hasMark := ally.Statuses[status.Marked]; hasMark {
			target = ally
			break
		}
	}

	// Fall back to any other debuff if no one is marked.
	if target == nil {
		target = b.allyWithDebuffInRange(u, purifyRange)
	}

	if target == nil {
		return nil
	}

	return b.simulateUseAbility(u, id, target.PosVal())
}
