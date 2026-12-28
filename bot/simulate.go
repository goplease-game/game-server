package bot

import (
	"math"
	"slices"

	"github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
)

type simAction struct {
	moveUnit   *game.HexCoord
	useAbility *useAbilityAction
}

type useAbilityAction struct {
	abilityID ability.ID
	target    *game.HexCoord
}

// simulateUnitTurn evaluates and returns the best action for the active unit.
// A kill comes first, then the scenarios of the abilities the unit has, then
// a basic attack on the best enemy it can hit, and at last a step towards
// its priority target.
// The scenarios look at abilities and stats, never at who the units are:
// the opponent can bring any party.
func (b *Bot) simulateUnitTurn(u *game.Unit) *simAction {
	if u.CurrentAP < 1 {
		return nil
	}
	if u.HasStatus(status.Hamstrung) {
		u.CurrentMP = 0 // the server says so only after it calls for the turn
	}
	if u.HasStatus(status.Disrupted) {
		// It is refused all but its basic attack: play it as if it had no more.
		all := u.Abilities
		defer func() { u.Abilities = all }()
		u.Abilities = slices.DeleteFunc(slices.Clone(all), func(id ability.ID) bool {
			return ability.ByID(id).Kind() == ability.KindActive
		})
	}

	if act := b.scenarioExecute(u); act != nil {
		return act
	}

	for _, sc := range abilityScenarios {
		if !u.HasAbility(own(u, sc.ability)) {
			continue
		}
		if act := scenarioOf(u, sc)(b, u); act != nil {
			return act
		}
	}

	if act := b.scenarioHardHit(u); act != nil {
		return act
	}

	if act := b.scenarioAttackBestTarget(u); act != nil {
		return act
	}

	return b.scenarioMoveTowardsPriorityTarget(u)
}

// findBestPositionForAOE finds the cell reachable by u (within MovePoints)
// that maximises the score returned by scoreFn(center, radius).
// Returns the best position and its score.
func findBestPositionForAOE(
	b *Bot,
	u *game.Unit,
	radius int,
	scoreFn func(b *Bot, u *game.Unit, center game.HexCoord, radius int) int,
) (game.HexCoord, int) {
	reachable := b.state.board.Cells.InRange(u.PosVal(), u.CurrentMP)

	bestPos := u.PosVal()
	bestScore := scoreFn(b, u, u.PosVal(), radius)

	for _, cell := range reachable {
		if cell.Unit != nil && cell.Unit.ID != u.ID {
			continue
		}
		if _, ok := game.PathCost(u.PosVal(), cell.Coord, u.CurrentMP, *b.state.board); !ok {
			continue // as far as that, but not on foot
		}
		score := scoreFn(b, u, cell.Coord, radius)
		if score > bestScore {
			bestScore = score
			bestPos = cell.Coord
		}
	}

	return bestPos, bestScore
}

// countAlliesInRadius counts allies of u within radius of center,
// matching the signature expected by findBestPositionForAOE.
func countAlliesInRadius(b *Bot, u *game.Unit, center game.HexCoord, radius int) int {
	count := 0

	cells := b.state.board.Cells.InRange(center, radius)
	for _, c := range cells {
		unit := b.unitAt(c.Coord)
		if unit != nil && unit.IsAlly(u) && unit.ID != u.ID {
			count++
		}
	}

	return count
}

// canReach reports whether the unit can reach the target considering
// both movement range and ability range.
func (b *Bot) canReach(u *game.Unit, target *game.Unit, abilityRange int) bool {
	_, ok := b.findAttackPosition(u, target, abilityRange)
	return ok
}

// findClosestReachableEnemy returns the nearest enemy reachable
// within movement + abilityRange, or nil if none can be reached.
func findClosestReachableEnemy(b *Bot, u *game.Unit, abilityRange int) *game.Unit {
	enemies := b.enemies(u)

	var best *game.Unit
	for _, e := range enemies {
		_, ok := b.findAttackPosition(u, e, abilityRange)
		if !ok {
			continue
		}
		if best == nil {
			best = e
			continue
		}
		if u.PosVal().Distance(e.PosVal()) < u.PosVal().Distance(best.PosVal()) {
			best = e
		}
	}
	return best
}

// findAbilityTarget returns the position to pass as Target to HandleAbility,
// and the position to move to before using the ability.
// Returns false if the ability cannot be used against the given target from current position.
func findAbilityTarget(b *Bot, u *game.Unit, target *game.Unit, abilityID ability.ID) (moveTo game.HexCoord, targetPos game.HexCoord, ok bool) {
	a := ability.ByID(abilityID)

	switch a.Activation {
	case ability.SelectFreeCell:
		// Target is a free cell within range, not a unit.
		// Find a free cell adjacent to the priority target within ability range.
		targetPos, ok = b.findFreeCellAdjacentTo(u, target, a.Range)
		if !ok {
			return
		}
		moveTo = u.PosVal() // no walking — ability itself handles repositioning
		return

	default:
		// Target is a unit — find a position from which u can hit it.
		moveTo, ok = b.findAttackPosition(u, target, a.Range)
		if !ok {
			return
		}
		targetPos = target.PosVal()
		return
	}
}

// findFreeCellAdjacentTo returns a free board cell adjacent to target
// reachable within stepRange hex steps from u's current position.
func (b *Bot) findFreeCellAdjacentTo(u *game.Unit, target *game.Unit, stepRange int) (game.HexCoord, bool) {
	neighbors := target.PosVal().Neighbors()
	for _, pos := range neighbors {
		// A target on the board's edge has neighbours off the board, and
		// holes have no cell either.
		c := b.cellAt(pos)
		if c == nil || c.Unit != nil {
			continue
		}
		if b.canAim(u.PosVal(), pos, stepRange) {
			return pos, true
		}
	}
	return game.HexCoord{}, false
}

// countEnemiesInRangeFrom counts enemies of u within radius of a given position.
// Used to evaluate AoE value before committing to a move.
func countEnemiesInRangeFrom(b *Bot, center game.HexCoord, u *game.Unit, radius int) int {
	count := 0
	cells := b.state.board.Cells.InRange(center, radius)
	for _, c := range cells {
		if c.Unit != nil && c.Unit.Alive() && c.Unit.IsEnemy(u) {
			count++
		}
	}

	return count
}

// findClosestEnemyWithBuffs returns the nearest reachable enemy
// that has at least one positive status effect, or nil.
func findClosestEnemyWithBuffs(b *Bot, u *game.Unit, abilityRange int) *game.Unit {
	enemies := b.enemies(u)

	var best *game.Unit
	for _, e := range enemies {
		if !hasPositiveStatus(e) {
			continue
		}
		_, ok := b.findAttackPosition(u, e, abilityRange)
		if !ok {
			continue
		}
		if best == nil {
			best = e
			continue
		}
		if u.PosVal().Distance(e.PosVal()) < u.PosVal().Distance(best.PosVal()) {
			best = e
		}
	}
	return best
}

// hasPositiveStatus reports whether the unit has any active positive status effect.
func hasPositiveStatus(u *game.Unit) bool {
	for _, v := range u.Statuses {
		if v.IsPositive() {
			return true
		}
	}
	return false
}

// hasNegativeStatus reports whether the unit has any active negative status effect.
func hasNegativeStatus(u *game.Unit) bool {
	for _, v := range u.Statuses {
		if v.IsNegative() {
			return true
		}
	}
	return false
}

// closestAlly returns the nearest living ally, excluding self. Returns nil if none.
func (b *Bot) closestAlly(u *game.Unit) *game.Unit {
	var best *game.Unit
	for _, other := range b.state.queue {
		if other.ID == u.ID || !other.IsAlly(u) {
			continue
		}
		if best == nil {
			best = other
			continue
		}
		if u.PosVal().Distance(other.PosVal()) < u.PosVal().Distance(best.PosVal()) {
			best = other
		}
	}

	return best
}

// adjacentPosition returns the free cell adjacent to target that u can
// walk to most cheaply within its movement points, going round units,
// corpses and holes, or false if none exists.
func (b *Bot) adjacentPosition(u *game.Unit, target *game.Unit) (game.HexCoord, bool) {
	neighbors := target.PosVal().Neighbors()

	var best game.HexCoord
	bestDist := -1

	for _, pos := range neighbors {
		unit := b.unitAt(pos)
		if unit != nil {
			continue
		}
		dist, ok := game.PathCost(u.PosVal(), pos, u.CurrentMP, *b.state.board)
		if !ok {
			continue
		}
		if bestDist < 0 || dist < bestDist {
			best = pos
			bestDist = dist
		}
	}

	return best, bestDist >= 0
}

// canAim reports whether a unit standing at from can aim an ability at to: it
// is within the ability's range and no wall stands between them.
func (b *Bot) canAim(from, to game.HexCoord, abilityRange int) bool {
	return from.Distance(to) <= abilityRange && b.state.board.Walls.ClearSight(from, to)
}

// distancesTo returns how far cells are from to. Where there are walls it is
// the way round them, past whoever stands on it: the straight distance would
// have a unit stop behind the wall its target is on the other side of.
func (b *Bot) distancesTo(to game.HexCoord) func(game.HexCoord) int {
	board := b.state.board
	if len(board.Walls) == 0 {
		return to.Distance
	}

	steps := map[game.HexCoord]int{to: 0}
	for queue := []game.HexCoord{to}; len(queue) > 0; queue = queue[1:] {
		for _, n := range queue[0].Neighbors() {
			if _, seen := steps[n]; !seen && board.CellExists(n) {
				steps[n] = steps[queue[0]] + 1
				queue = append(queue, n)
			}
		}
	}

	return func(c game.HexCoord) int {
		if d, ok := steps[c]; ok {
			return d
		}

		return math.MaxInt
	}
}

// simulateMoveTowards moves unit `u` along a valid path toward `targetPos`.
// It leverages game.ReachableCells to fully avoid walls and occupied hexes.
func (b *Bot) simulateMoveTowards(u *game.Unit, targetPos game.HexCoord) *simAction {
	// Gather all hexes reachable within the unit's remaining Movement Points.
	reachable := game.ReachableCells(u.PosVal(), u.CurrentMP, *b.state.board)
	if len(reachable) == 0 {
		return nil
	}

	bestPos := u.PosVal()
	distance := b.distancesTo(targetPos)
	bestDist := distance(bestPos)

	for _, coord := range reachable {
		// Never path through or end a turn on an occupied cell.
		if cell := b.cellAt(coord); cell != nil && cell.Unit != nil {
			continue
		}

		d := distance(coord)
		if d < bestDist {
			bestDist = d
			bestPos = coord
		}
	}

	// If no progress can be made toward the target, stay stationary.
	if bestPos == u.PosVal() {
		return nil
	}

	b.placeUnitAt(u, bestPos)

	return &simAction{
		moveUnit: &bestPos,
	}
}

// alliesInRange returns u's living allies, u included, that u can aim an
// ability of the given range at.
func (b *Bot) alliesInRange(u *game.Unit, radius int) []*game.Unit {
	units := []*game.Unit{}

	cells := b.state.board.Cells.InRange(u.PosVal(), radius)

	for _, c := range cells {
		if c.Unit != nil && !c.Unit.IsDead && c.Unit.IsAlly(u) && b.canAim(u.PosVal(), c.Coord, radius) {
			units = append(units, c.Unit)
		}
	}

	return units
}

// simulateMoveAndUseAbility moves the unit to moveTo (if different from current position)
// and then applies the given ability at targetPos.
func (b *Bot) simulateMoveAndUseAbility(u *game.Unit, moveTo game.HexCoord, abilityID ability.ID, targetPos game.HexCoord) *simAction {
	sim := &simAction{}

	if moveTo != u.PosVal() {
		b.placeUnitAt(u, moveTo)
		sim.moveUnit = &moveTo
	}

	sim.useAbility = &useAbilityAction{
		abilityID: abilityID,
		target:    &targetPos,
	}

	return sim
}

// simulateUseAbility applies an ability to the given target position
// and returns the resulting actions.
func (b *Bot) simulateUseAbility(_ *game.Unit, abilityID ability.ID, targetPos game.HexCoord) *simAction {
	return &simAction{
		useAbility: &useAbilityAction{
			abilityID: abilityID,
			target:    &targetPos,
		},
	}
}

// findMostWoundedAllyInRange returns the ally (or self) within healRange
// with the lowest CurrentHP relative to BaseHP.
// Returns nil if all units in range are at full HP.
func (b *Bot) mostWoundedAllyInRange(u *game.Unit, healRange int) *game.Unit {
	candidates := append(b.alliesInRange(u, healRange), u)

	var best *game.Unit
	for _, ally := range candidates {
		if ally.CurrentHP >= ally.BaseHP {
			continue
		}
		if best == nil {
			best = ally
			continue
		}
		if ally.CurrentHP < best.CurrentHP {
			best = ally
		}
	}

	return best
}

// findAllyWithDebuffInRange returns the first ally (or self) within range
// that has at least one negative status effect, or nil.
func (b *Bot) allyWithDebuffInRange(u *game.Unit, abilityRange int) *game.Unit {
	candidates := append(b.alliesInRange(u, abilityRange), u)

	for _, ally := range candidates {
		if hasNegativeStatus(ally) {
			return ally
		}
	}

	return nil
}
