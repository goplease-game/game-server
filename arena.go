package game

import (
	"cmp"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/party"
)

var (
	// ErrAbilityIsPassive is returned when attempting to activate a passive ability.
	ErrAbilityIsPassive = errors.New("ability is passive and cannot be activated")

	// ErrNotEnoughAP is returned when neither action points nor phantom AP are available.
	ErrNotEnoughAP = errors.New("not enough AP")

	// ErrTargetRequired is returned when an ability requires a target but none was provided.
	ErrTargetRequired = errors.New("ability requires a target")

	// ErrTargetOutOfRange is returned when the target is outside the ability range.
	ErrTargetOutOfRange = errors.New("target out of range")

	// ErrTargetOutOfSight is returned when a wall stands between the unit and the target.
	ErrTargetOutOfSight = errors.New("target out of sight")

	// ErrNoUnitAtTarget is returned when there is no unit at the target cell.
	ErrNoUnitAtTarget = errors.New("no unit at target cell")

	// ErrCannotTargetAlly is returned when an ability cannot target allied units.
	ErrCannotTargetAlly = errors.New("cannot target ally")

	// ErrCannotTargetEnemy is returned when an ability cannot target enemy units.
	ErrCannotTargetEnemy = errors.New("cannot target enemy")

	// ErrCannotTargetSelf is returned when an ability cannot target self.
	ErrCannotTargetSelf = errors.New("cannot target self")

	// ErrMustTargetSelf is returned when an ability must target the caster itself.
	ErrMustTargetSelf = errors.New("must target self")

	// ErrNoActingUnit is returned when there is no unit currently acting.
	ErrNoActingUnit = errors.New("no acting unit")

	// ErrNotYourTurn is returned when a player tries to act outside their turn.
	ErrNotYourTurn = errors.New("not your turn")

	// ErrNoAbilityHandler is returned when no handler exists for the ability.
	ErrNoAbilityHandler = errors.New("no handler for ability")

	// ErrNoAPAndNoPhantomAP is returned when the unit has no AP and no Phantom AP available.
	ErrNoAPAndNoPhantomAP = errors.New("no AP or Phantom AP")

	// ErrMaxPhantomAPUsed is returned when the unit has already spent max Phantom AP this turn.
	ErrMaxPhantomAPUsed = errors.New("max Phantom AP already spent this turn")

	// ErrUnitNotFoundAtPosition is returned when no unit exists at the specified position.
	ErrUnitNotFoundAtPosition = errors.New("unit not found at position")

	// ErrActingUnitNotFound is returned when there is no currently acting unit in the arena.
	ErrActingUnitNotFound = errors.New("acting unit not found")

	// ErrPlayerNotFound is returned when the specified player does not exist.
	ErrPlayerNotFound = errors.New("player not found")

	// ErrUnitNotActive is returned when the unit is not the currently active unit.
	ErrUnitNotActive = errors.New("unit is not active")

	// ErrUnitNotFound is returned when the acting unit cannot be found.
	ErrUnitNotFound = errors.New("acting unit not found")

	// ErrUnitNotOwnedByPlayer is returned when a unit does not belong to the player.
	ErrUnitNotOwnedByPlayer = errors.New("unit does not belong to player")

	// ErrCellNotFound is returned when the target cell does not exist on the board.
	ErrCellNotFound = errors.New("cell not found")

	// ErrCellOccupied is returned when the target cell already contains a unit.
	ErrCellOccupied = errors.New("cell is occupied")

	// ErrNotEnoughMovementPoints is returned when unit does not have enough movement points.
	ErrNotEnoughMovementPoints = errors.New("not enough movement points")

	// ErrNotPlacementTurn indicates that it is not the player's turn to place a unit.
	ErrNotPlacementTurn = errors.New("not your turn to place")

	// ErrCellNotInPlacementZone indicates that the cell is not a valid placement zone for the player.
	ErrCellNotInPlacementZone = errors.New("cell is not a placement zone")

	// ErrUnitNotInHand indicates that the requested unit template is not available in the player's hand.
	ErrUnitNotInHand = errors.New("unit not found in hand")

	// ErrCannotTargetCorpse is returned when an ability that can't affect corpses targets one.
	ErrCannotTargetCorpse = errors.New("cannot target corpse")

	// ErrMustTargetCorpse is returned when an ability that takes only corpses targets something else.
	ErrMustTargetCorpse = errors.New("must target a corpse")
)

// Arena holds the full state, spatial matrix, turn queues, and metadata of a single active game match.
type Arena struct {
	mu sync.Mutex

	ID         ds.ID
	Board      *Board
	Players    [2]*Player
	UnitsQueue []*Unit

	CurrentRound int
	ActivePlayer int // 0 or 1 whose turn is
	ActiveUnitID ds.ID

	Phase                  RoundPhase
	UnitsPerPlacementPhase int

	DisableGameOver  bool
	DisableBot       bool
	DisableTurnTimer bool

	// LoseOnFirstDeath makes the first player lose as soon as one of their
	// units dies, not when the last one does. Puzzle scenarios use it for
	// goals like "every hero must survive".
	LoseOnFirstDeath bool

	// WinAfterRounds, when above zero, makes the first player win once that
	// many rounds are over with the game still on. Puzzle scenarios use it
	// for goals like "hold out for 5 rounds".
	WinAfterRounds int
	heldOut        bool // the rounds of WinAfterRounds are over

	// DisablePhantomAP grants no Phantom AP to either player, however uneven
	// the unit counts. Puzzle scenarios use it to keep a fight outnumbered.
	DisablePhantomAP bool

	// Friendly is set for games started from a friend room. They never count
	// towards the ladder.
	Friendly bool

	// Endless, when set, makes the match an endless run: see EnableEndless.
	Endless *Endless

	// Joining, if set, returns the units that join the battle now, each with its
	// owner and position: foes of a dungeon a hero has come upon. It returns
	// a unit only once.
	Joining func() []*Unit
	// InSight, if set, reports whether the two sides see each other. Once they
	// have not for EscapeTurns of everyone's turns, the battle ends.
	InSight     func() bool
	unseenTurns int // how many turns in a row they have not

	Stats *Stats

	// fielded holds each player's units as they entered the match, keyed by
	// player ID, to tell at the end which of them survived.
	fielded map[ds.ID][]*Unit
}

// NewArena initializes and returns a pointer to a new Arena instance linking two competitive players.
// It snapshots both parties into Stats.Parties.
func NewArena(p1, p2 *Player) *Arena {
	a := &Arena{
		ID:                     ds.NewID(),
		Players:                [2]*Player{p1, p2},
		UnitsQueue:             []*Unit{},
		ActivePlayer:           rand.IntN(2), //nolint:gosec
		Phase:                  PlacementPhase,
		Board:                  NewBoard(),
		UnitsPerPlacementPhase: UnitsPerPlacementPhase,
		Stats:                  NewGameStats(time.Now()),
	}

	a.snapshotParties()

	return a
}

// FinalizeStats closes the match statistics at now: scores, the round count
// and which fielded units survived.
func (a *Arena) FinalizeStats(now time.Time) {
	a.Stats.Finalize(now, a.CurrentRound)

	for id, units := range a.fielded {
		snap := a.Stats.Parties[id]
		if snap == nil {
			continue
		}
		for i, u := range units {
			snap.Units[i].Survived = !u.IsDead
		}
	}
}

// CheckGameOver returns the loser's array index if one side has no living units left but pets, or -1 if the game continues.
// With LoseOnFirstDeath the first player loses once any of their units is dead.
// With WinAfterRounds the second player loses once that many rounds are over.
// In an endless run only the first player can lose.
func (a *Arena) CheckGameOver() int {
	if a.LoseOnFirstDeath && a.hasDeadUnit(a.Players[0].ID) {
		return 0
	}
	if a.heldOut {
		return 1
	}

	for i, p := range a.Players {
		// The enemy of an endless run never runs out: the dead come back.
		if a.Endless != nil && i == 1 {
			continue
		}

		hasAlive := false
		for _, u := range a.UnitsQueue {
			if u.OwnerID == p.ID && !u.IsDead && !u.Pet {
				hasAlive = true
				break
			}
		}
		if !hasAlive && len(a.UnitsQueue) > 0 {
			return i
		}
	}

	return -1
}

// ActingUnit finds and returns the pointer to the unit that currently possesses the active turn token.
func (a *Arena) ActingUnit() *Unit {
	for _, u := range a.UnitsQueue {
		if a.ActiveUnitID == u.ID {
			return u
		}
	}

	return nil
}

// MarkPlayerReady flags the designated player as ready for the next round and returns if both players are ready.
func (a *Arena) MarkPlayerReady(playerID ds.ID) (bothReady bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	_, idx := a.playerByID(playerID)
	if idx < 0 {
		return false
	}
	a.Players[idx].Ready = true

	return a.IsPlayersReady()
}

// IsPlayersReady evaluates if both players in the match have toggled their ready status flags.
func (a *Arena) IsPlayersReady() bool {
	return a.Players[0].Ready && a.Players[1].Ready
}

// IsPlayerPlacementDone verifies if a player has exhausted their available units or filled their placement cap.
func (a *Arena) IsPlayerPlacementDone(idx int) bool {
	p := a.Players[idx]
	return p.UnitsPlacedThisRound >= a.UnitsPerPlacementPhase || len(p.Units) == 0
}

// PlacementActorIndex determines which player's turn it is to deploy a unit during the placement phase.
func (a *Arena) PlacementActorIndex() int {
	p1 := a.Players[0].UnitsPlacedThisRound
	p2 := a.Players[1].UnitsPlacedThisRound
	if p2 < p1 {
		return 1
	}

	return 0 // tie-breaker: P1
}

// PlayerByUnitID retrieves the player instance owning the specified unit ID along with their match index.
func (a *Arena) PlayerByUnitID(unitID ds.ID) (*Player, int) {
	for _, u := range a.UnitsQueue {
		if u.ID == unitID {
			for i, p := range a.Players {
				if p.ID == u.OwnerID {
					return p, i
				}
			}
		}
	}

	return nil, -1
}

// PlayerByID locates and returns a player object based on their personal unique identity string.
func (a *Arena) PlayerByID(id ds.ID) (*Player, int) {
	for i, p := range a.Players {
		if p.ID == id {
			return p, i
		}
	}
	return nil, -1
}

// PlaceUnitFromHandToBoard binds a chosen unit from a player's hand onto a safe zone grid cell on the game map.
func (a *Arena) PlaceUnitFromHandToBoard(templateID int, at HexCoord, playerID ds.ID) (*Unit, error) {
	player, playerIdx := a.PlayerByID(playerID)
	if player == nil {
		return nil, ErrPlayerNotFound
	}

	if a.PlacementActorIndex() != playerIdx {
		return nil, ErrNotPlacementTurn
	}

	cell, ok := a.Board.Cells[at]
	if !ok || cell == nil {
		return nil, ErrCellNotFound
	}
	if cell.Unit != nil {
		return nil, ErrCellOccupied
	}
	if !cell.IsSafeZone || cell.SafeZonePlayer != playerIdx {
		return nil, ErrCellNotInPlacementZone
	}

	u := player.PopUnitFromHand(templateID)
	if u == nil {
		return nil, ErrUnitNotInHand
	}

	u.Pos = &at
	cell.Unit = u
	player.UnitsPlacedThisRound++
	a.UnitsQueue = append(a.UnitsQueue, u)

	return u, nil
}

// MoveUnit validates movement cost, consumes movement points, and transitions a unit to a target cell.
func (a *Arena) MoveUnit(unitID ds.ID, to HexCoord, playerID ds.ID) (sts ApplyStates, err error) {
	player, _ := a.PlayerByID(playerID)
	if player == nil {
		return ApplyStates{}, ErrPlayerNotFound
	}

	if a.ActiveUnitID != unitID {
		return ApplyStates{}, ErrUnitNotActive
	}

	u := a.ActingUnit()
	if u == nil {
		return ApplyStates{}, ErrUnitNotFound
	}

	if u.OwnerID != playerID {
		return ApplyStates{}, ErrUnitNotOwnedByPlayer
	}

	cell, ok := a.Board.Cells[to]
	if !ok || cell == nil {
		return ApplyStates{}, ErrCellNotFound
	}
	if cell.Unit != nil {
		return ApplyStates{}, ErrCellOccupied
	}

	// The walk goes round units, corpses and holes, so it can be longer
	// than the straight distance, and it costs its length.
	dist, ok := PathCost(u.PosVal(), to, u.CurrentMP, *a.Board)
	if !ok {
		return ApplyStates{}, ErrNotEnoughMovementPoints
	}

	u.CurrentMP -= dist
	u.movedThisTurn = u.movedThisTurn || dist > 0
	a.Stats.RecordMovement(playerID, dist)

	sts.ToSelf(ApplyState{SetMP: new(u.CurrentMP), ToUnitID: unitID})
	sts.With(a.relocateUnit(u, to))

	return sts, nil
}

// EndTurn decrements active statuses, cycles skill cooldowns, decays shield layers, and prompts the unit queue forward.
func (a *Arena) EndTurn(playerID ds.ID) (state ApplyStates, err error) {
	if a.ActiveUnitID.IsNil() {
		if a.Players[a.ActivePlayer].ID != playerID {
			err = ErrNotYourTurn
			return
		}
		return
	}

	u := a.ActingUnit()
	if u == nil {
		err = ErrActingUnitNotFound
		return
	}
	if u.OwnerID != playerID {
		err = ErrNotYourTurn
		return
	}

	// Decrease status durations
	for t, sv := range inOrder(u.Statuses) {
		h, ok := statusHandlers[t]
		if ok && h != nil && h.onTurnEnd != nil {
			state.With(h.onTurnEnd(a, u, sv))
		}

		if sv.Duration == status.Permanent {
			continue
		}

		sv.Duration--
		if sv.Duration < 1 {
			if h != nil && h.onRemove != nil {
				state.With(h.onRemove(a, u, sv))
			}
			u.RemoveStatus(t)
			state.ToAll(ApplyState{RemoveStatus: &t, ToUnitID: u.ID})
		} else {
			u.Statuses[t] = sv
			state.ToAll(ApplyState{
				SetStatusDuration: map[status.Type]int{t: sv.Duration},
				ToUnitID:          u.ID,
			})
		}
	}

	// Reduce ability cooldowns. Per-round ones wait for the next round.
	for abID, cd := range inOrder(u.Cooldowns) {
		if ability.ByID(abID).PerRound {
			continue
		}
		if cd > 0 {
			cd--
			u.Cooldowns[abID] = cd
			state.ToAll(ApplyState{SetCooldown: &map[ability.ID]int{abID: cd}, ToUnitID: u.ID})
		}
	}

	// Shield decays by 1 every turn, unless the unit ends it next to a Bodyguard.
	bodyguard, guarded := useBodyguardAbility(a, u)
	state.With(bodyguard)
	if u.CurrentShield > 0 && !guarded {
		u.CurrentShield--
		state.ToAll(ApplyState{SetShield: &u.CurrentShield, ToUnitID: u.ID})
	}
	u.movedThisTurn = false

	a.advanceActiveUnit()

	return state, nil
}

// UnitAt queries the board coordinates and returns the occupant unit pointer if present.
func (a *Arena) UnitAt(pos HexCoord) *Unit {
	c := a.Board.Cells[pos]
	if c != nil {
		return c.Unit
	}

	return nil
}

// ShouldUnitAt extracts the unit sitting on a tile or throws an descriptive error message if empty.
func (a *Arena) ShouldUnitAt(pos HexCoord) (*Unit, error) {
	unit := a.UnitAt(pos)
	if unit == nil {
		return nil, ErrUnitNotFoundAtPosition
	}

	return unit, nil
}

// UseAbility validates action point reserves, runs validation mechanics, and executes custom ability handler functions.
func (a *Arena) UseAbility(req UseAbilityPayload, playerID ds.ID) (state ApplyStates, err error) {
	u := a.ActingUnit()
	if u == nil {
		return ApplyStates{}, ErrNoActingUnit
	}
	if u.OwnerID != playerID {
		return ApplyStates{}, ErrNotYourTurn
	}

	// It may have gone to another level since the player chose it.
	req.AbilityID = u.abilityNow(req.AbilityID)
	ab := ability.ByID(req.AbilityID)

	err = a.ValidateAbilityUse(u, ab, req.Target)
	if err != nil {
		return
	}

	var target HexCoord
	if req.Target != nil {
		target = *req.Target
	}

	// Passive abilities do not consume AP.
	if !ab.IsPassive {
		if u.CurrentAP > 0 {
			u.CurrentAP--
			state.ToAll(ApplyState{SetAP: &u.CurrentAP, ToUnitID: u.ID})
		} else {
			player, _ := a.PlayerByID(playerID)

			if player == nil || player.PhantomAP < 1 {
				return ApplyStates{}, ErrNoAPAndNoPhantomAP
			}
			if u.PhantomAPUsedThisTurn >= MaxPhantomAPPerUnitPerTurn {
				return ApplyStates{}, ErrMaxPhantomAPUsed
			}

			player.PhantomAP--
			player.PhantomAPSpent++
			u.PhantomAPUsedThisTurn++

			state.ToSelf(ApplyState{SetPhantomAP: &player.PhantomAP})
		}
	}

	handler, ok := abilityHandlers[ab.ID]
	if !ok {
		handler, ok = abilityHandlers[ab.Base]
	}
	if !ok {
		return ApplyStates{}, ErrNoAbilityHandler
	}

	event := abilityUsedEvent{
		By: u,
		Ab: ab,
		At: target,
	}
	handlerStates, err := handler(a, event)
	if err != nil {
		return state, err
	}

	state.With(handlerStates)
	state.ToOpp(ApplyState{
		ToUnitID:   u.ID,
		UseAbility: new(req),
	})

	u.SetCooldown(ab.ID, u.cooldownOf(ab))
	u.noteUse(ab.ID)
	a.Stats.RecordAbilityUse(u.OwnerID, string(ab.ID))

	return state, nil
}

// ResetRoundCooldowns makes the abilities that work once per round ready
// again. It is called when a new round starts.
func (a *Arena) ResetRoundCooldowns() (state ApplyStates) {
	for _, u := range a.UnitsQueue {
		for abID, cd := range inOrder(u.Cooldowns) {
			if cd <= 0 || !ability.ByID(abID).PerRound {
				continue
			}

			u.SetCooldown(abID, 0)
			state.ToAll(ApplyState{SetCooldown: &map[ability.ID]int{abID: 0}, ToUnitID: u.ID})
		}
	}

	return
}

// DealDamageToUnit processes an incoming damage event against a unit, reducing shields first before harming health points.
// Damage to a corpse goes to DamageCorpse.
func (a *Arena) DealDamageToUnit(source, target *Unit, val int) (state ApplyStates) {
	if target.IsDead {
		return a.DamageCorpse(target, val)
	}

	defer func() {
		if !state.IsEmpty() {
			state.With(triggers.DamageReceived(a, source, target))
			state.With(triggers.DamageDealt(a, source, target))
		}
	}()

	val += executionerBonus(source, target, val)
	triggerStatusOnDamageCalculated(a, target, &val)

	var shieldRemoved int
	if target.CurrentShield > 0 {
		if target.CurrentShield < val {
			shieldRemoved = target.CurrentShield
			target.CurrentShield = 0
			val -= shieldRemoved
		} else {
			shieldRemoved = val
			target.CurrentShield -= val
			val = 0
		}
	}

	if shieldRemoved > 0 {
		state.ToAll(
			ApplyState{ChangeShield: new(-shieldRemoved), ToUnitID: target.ID},
			ApplyState{SetShield: new(target.CurrentShield), ToUnitID: target.ID},
		)
		a.Stats.RecordShieldDestroyed(target.OwnerID, shieldRemoved)
	}

	// Shield fully absorbed the damage
	if val == 0 {
		return state
	}

	taken := min(val, target.CurrentHP)
	state.With(a.takeHP(source, target, val))
	state.With(useBloodthirstAbility(a, source, taken))

	return state
}

// DamageCorpse reduces a corpse's HP and removes it from the board when HP reaches 0.
// Any hit takes at most 1 HP, so a corpse withstands CorpseHP hits (or rounds) whatever the damage.
// Corpses have no shield and don't fire damage triggers.
func (a *Arena) DamageCorpse(corpse *Unit, val int) (state ApplyStates) {
	val = min(val, 1, corpse.CurrentHP)
	if val <= 0 {
		return
	}

	corpse.CurrentHP -= val
	state.ToAll(
		ApplyState{ChangeHP: new(-val), ToUnitID: corpse.ID},
		ApplyState{SetHP: new(corpse.CurrentHP), ToUnitID: corpse.ID},
	)

	if corpse.CurrentHP <= 0 {
		state.With(a.removeCorpse(corpse))
	}

	return
}

// DecayCorpses takes 1 HP from every corpse on the board. Called at the start of every round.
func (a *Arena) DecayCorpses() (state ApplyStates) {
	for _, c := range a.Board.Cells.inRows() {
		if c != nil && c.Unit != nil && c.Unit.IsDead {
			state.With(a.DamageCorpse(c.Unit, 1))
		}
	}

	return
}

// Corpses returns corpses within radius of the given position.
func (a *Arena) Corpses(from HexCoord, radius int) []*Unit {
	var units []*Unit
	for _, c := range a.Board.Cells.InRangeHavingUnit(from, radius) {
		if c.Unit.IsDead {
			units = append(units, c.Unit)
		}
	}

	return units
}

// RemoveUnitFromQueue extracts a dead or missing unit out of the initiative loop array and shifts indices if needed.
func (a *Arena) RemoveUnitFromQueue(unitID ds.ID) {
	removedIdx := -1
	for i, u := range a.UnitsQueue {
		if u.ID == unitID {
			removedIdx = i
			a.UnitsQueue = append(a.UnitsQueue[:i], a.UnitsQueue[i+1:]...)
			break
		}
	}

	if removedIdx < 0 {
		return
	}

	if a.ActiveUnitID != unitID {
		return
	}

	if removedIdx < len(a.UnitsQueue) {
		a.ActiveUnitID = a.UnitsQueue[removedIdx].ID
	} else {
		a.ActiveUnitID = ds.NilID
	}
}

// RecalculatePhantomAP dynamically calculates the compensation action points assigned due to asymmetrical team populations.
// A player is owed the difference in unit counts per round, less what they
// already spent this round: a death mid-round changes the counts but must not
// refill spent Phantom AP. The session clears Player.PhantomAPSpent when a round starts.
func (a *Arena) RecalculatePhantomAP() (state ApplyStates) {
	counts := [2]int{}
	for i, p := range a.Players {
		for _, u := range a.UnitsQueue {
			if u.OwnerID == p.ID {
				counts[i]++ //nolint:gosec
			}
		}
	}

	for i := range a.Players {
		delta := counts[1-i] - counts[i] //nolint:gosec
		a.Players[i].PhantomAP = max(0, delta-a.Players[i].PhantomAPSpent)
		if a.DisablePhantomAP {
			a.Players[i].PhantomAP = 0
		}
	}

	state.ToSelf(ApplyState{SetPhantomAP: new(a.Players[a.ActivePlayer].PhantomAP)})
	state.ToOpp(ApplyState{SetPhantomAP: new(a.Players[1-a.ActivePlayer].PhantomAP)})

	return state
}

// AlliesInRange locates friendly units sitting within a radial threshold relative to a certain coordinate source.
func (a *Arena) AlliesInRange(u *Unit, radius int) []*Unit {
	units := []*Unit{}
	cells := a.Board.Cells.InRangeHavingUnit(u.PosVal(), radius)
	for _, c := range cells {
		if !c.Unit.Alive() || c.Unit.IsEnemy(u) {
			continue
		}

		units = append(units, c.Unit)
	}

	return units
}

// EnemiesInRange locates opposing force units positioned inside a radial zone extending from the target host.
func (a *Arena) EnemiesInRange(u *Unit, radius int) []*Unit {
	units := []*Unit{}
	cells := a.Board.Cells.InRangeHavingUnit(u.PosVal(), radius)
	for _, c := range cells {
		if !c.Unit.Alive() || c.Unit.IsAlly(u) {
			continue
		}

		units = append(units, c.Unit)
	}

	return units
}

// AlliesReachingWith returns the friendly units whose passive base, or one made after
// it, reaches u.
func (a *Arena) AlliesReachingWith(u *Unit, base ability.ID) []*Unit {
	units := []*Unit{}
	cells := a.Board.Cells.InReachOfUnitPassive(u.PosVal(), base)
	for _, c := range cells {
		if !c.Unit.Alive() || c.Unit.IsEnemy(u) {
			continue
		}

		units = append(units, c.Unit)
	}

	return units
}

// EnemiesReachingWith returns the opposing units whose passive base, or one made after
// it, reaches u.
func (a *Arena) EnemiesReachingWith(u *Unit, base ability.ID) []*Unit {
	units := []*Unit{}
	cells := a.Board.Cells.InReachOfUnitPassive(u.PosVal(), base)
	for _, c := range cells {
		if !c.Unit.Alive() || c.Unit.IsAlly(u) {
			continue
		}

		units = append(units, c.Unit)
	}

	return units
}

// CountEnemiesInRange aggregates the raw summation of nearby enemy units, optimization breaks early if requested.
func (a *Arena) CountEnemiesInRange(u *Unit, rangeN int, atLeastOpt ...int) (count int) {
	var atLeast int
	if len(atLeastOpt) > 0 {
		atLeast = atLeastOpt[0]
	}

	for to, cell := range a.Board.Cells {
		if cell.Unit == nil || cell.Unit.IsDead {
			continue
		}
		if cell.Unit.IsAlly(u) {
			continue
		}

		if u.Pos.Distance(to) <= rangeN {
			count++
			if atLeast > 0 && count >= atLeast {
				break
			}
		}
	}

	return
}

// CellOccupied checks the coordinate cells mapping index to confirm whether any living unit occupies it.
func (a *Arena) CellOccupied(at HexCoord) (ok bool) {
	c := a.Board.Cells[at]
	if c == nil {
		return
	}

	return c.Unit != nil
}

// ValidateAbilityUse guarantees target coordinates match structural requirements and rules of active execution.
func (a *Arena) ValidateAbilityUse(caster *Unit, ab ability.Ability, targetAt *HexCoord) error {
	err := caster.ValidateAbilityUse(ab.ID)
	if err != nil {
		return err
	}

	if ab.IsPassive {
		return abilityErr(ab.ID, ErrAbilityIsPassive)
	}

	for t, sv := range inOrder(caster.Statuses) {
		h := statusHandlers[t]
		if h == nil || h.validateAbilityTarget == nil {
			continue
		}

		err := h.validateAbilityTarget(a, caster, ab, targetAt, sv)
		if err != nil {
			return err
		}
	}

	if !ab.IsPassive && caster.CurrentAP < 1 {
		player, _ := a.PlayerByID(caster.OwnerID)
		if player == nil || player.PhantomAP < 1 {
			return abilityErr(ab.ID, ErrNotEnoughAP)
		}
	}

	if ab.Activation != ability.Instant && targetAt == nil {
		return abilityErr(ab.ID, ErrTargetRequired)
	}

	if targetAt == nil || ab.Activation == ability.Instant {
		return nil
	}

	cell := a.Board.Cells[*targetAt]
	if cell == nil {
		return abilityErr(ab.ID, ErrCellNotFound)
	}
	if ab.Activation == ability.SelectFreeCell && cell.Unit != nil {
		return abilityErr(ab.ID, ErrCellOccupied)
	}

	rangeN := ab.Range
	if ab.Area != "" {
		rangeN = ab.AreaRadius
	}

	if caster.Pos.Distance(*targetAt) > rangeN {
		return abilityErr(ab.ID, ErrTargetOutOfRange)
	}
	if !a.Board.Walls.ClearSight(caster.PosVal(), *targetAt) {
		return abilityErr(ab.ID, ErrTargetOutOfSight)
	}

	if ab.ID.Is(ability.Haste) {
		if err := validateHasteTarget(a.UnitAt(*targetAt)); err != nil {
			return err
		}
	}

	return a.validateAbilityTargetMode(caster, ab, targetAt)
}

// hasDeadUnit reports whether a unit of the player lies dead on the board.
// The dead leave the queue but stay on the board as corpses.
func (a *Arena) hasDeadUnit(playerID ds.ID) bool {
	for _, c := range a.Board.Cells {
		if c != nil && c.Unit != nil && c.Unit.IsDead && c.Unit.OwnerID == playerID {
			return true
		}
	}

	return false
}

// nothingToPlace reports whether the arena is about to place units while
// neither player has any in hand, as a prepared scenario arena is.
func (a *Arena) nothingToPlace() bool {
	if a.Phase != PlacementPhase {
		return false
	}
	for _, p := range a.Players {
		if p != nil && p.HasUnitsInHand() {
			return false
		}
	}

	return true
}

// validateAbilityTargetMode checks the unit at targetAt against ab's TargetMode rules.
func (a *Arena) validateAbilityTargetMode(caster *Unit, ab ability.Ability, targetAt *HexCoord) error {
	target := a.UnitAt(*targetAt)

	// Corpses, friendly or enemy, can be targeted only by abilities that hit or move them.
	if target != nil && target.IsDead {
		if !ab.TargetsCorpses {
			return abilityErr(ab.ID, ErrCannotTargetCorpse)
		}
		return nil
	}

	switch ab.TargetMode {
	case ability.TargetEnemies, ability.TargetEnemiesAndSelf:
		if target == nil {
			return abilityErr(ab.ID, ErrNoUnitAtTarget)
		}
		if target.OwnerID == caster.OwnerID {
			return abilityErr(ab.ID, ErrCannotTargetAlly)
		}

	case ability.TargetAllies, ability.TargetAlliesAndSelf:
		if target == nil {
			return abilityErr(ab.ID, ErrNoUnitAtTarget)
		}
		if target.OwnerID != caster.OwnerID {
			return abilityErr(ab.ID, ErrCannotTargetEnemy)
		}
		if target.ID == caster.ID && ab.TargetMode == ability.TargetAllies {
			return abilityErr(ab.ID, ErrCannotTargetSelf)
		}

	case ability.TargetSelf:
		if target == nil || target.ID != caster.ID {
			return abilityErr(ab.ID, ErrMustTargetSelf)
		}

	case ability.TargetAny, ability.TargetAnyAndSelf:
		if target == nil {
			return abilityErr(ab.ID, ErrNoUnitAtTarget)
		}
		if target.ID == caster.ID && ab.TargetMode == ability.TargetAny {
			return abilityErr(ab.ID, ErrCannotTargetSelf)
		}

	case ability.TargetCorpses: // a corpse returned above
		return abilityErr(ab.ID, ErrMustTargetCorpse)
	}

	return nil
}

// unitByID resolves and yields a matching internal unit object pointer using its unique structural identity key.
func (a *Arena) unitByID(unitID ds.ID) *Unit {
	for _, u := range a.UnitsQueue {
		if u.ID == unitID {
			return u
		}
	}

	return nil
}

// advanceActiveUnit shifts the turn ownership pointer onto the next sequential unit index inside
// the initiative list. If the current active unit is no longer present in the queue (e.g. it was
// removed by some path other than RemoveUnitFromQueue's own reassignment), the active unit is
// reset to nil rather than left pointing at a stale ID.
func (a *Arena) advanceActiveUnit() {
	for i, u := range a.UnitsQueue {
		if u.ID == a.ActiveUnitID {
			if i+1 < len(a.UnitsQueue) {
				a.ActiveUnitID = a.UnitsQueue[i+1].ID
			} else {
				a.ActiveUnitID = ds.NilID
			}
			return
		}
	}

	a.ActiveUnitID = ds.NilID
}

// relocateUnit updates spatial matrix references and executes corresponding trigger registrations for movement.
func (a *Arena) relocateUnit(u *Unit, to HexCoord) (sts ApplyStates) {
	a.Board.Cells[u.PosVal()].Unit = nil
	u.Pos = &to
	a.Board.Cells[to].Unit = u

	return triggers.UnitMoved(a, u)
}

// playerByID resolves and returns a player reference and their index position from a given unique ID.
func (a *Arena) playerByID(id ds.ID) (*Player, int) {
	for i, p := range a.Players {
		if p.ID == id {
			return p, i
		}
	}

	return nil, -1
}

// removeCorpse clears the corpse's cell.
func (a *Arena) removeCorpse(corpse *Unit) (state ApplyStates) {
	if c := a.Board.Cells[corpse.PosVal()]; c != nil && c.Unit == corpse {
		c.Unit = nil
	}
	a.endlessCorpseGone(corpse)
	state.ToAll(ApplyState{RemoveCorpse: true, ToUnitID: corpse.ID})

	return
}

func abilityErr(id ability.ID, err error) error {
	return fmt.Errorf("ability %s: %w", string(id), err)
}

// takeHP takes val HP from a living target, past any shield, and kills it
// at 0 HP. source, if known, gets the damage and the kill in the stats.
// It fires no damage triggers: DealDamageToUnit does that for hits.
func (a *Arena) takeHP(source, target *Unit, val int) (state ApplyStates) {
	postShieldDamage := val
	if target.CurrentHP < val {
		val = target.CurrentHP
	}

	if source != nil {
		a.Stats.RecordDamage(source.OwnerID, target.OwnerID, postShieldDamage, postShieldDamage-val)
	}

	target.CurrentHP -= val
	state.ToAll(
		ApplyState{ChangeHP: new(-val), ToUnitID: target.ID},
		ApplyState{SetHP: new(target.CurrentHP), ToUnitID: target.ID},
	)

	if target.CurrentHP <= 0 {
		target.IsDead = true
		state.With(triggers.SomebodyJustExpectedlyDied(a, target))

		if target.IsDead {
			if source != nil {
				a.Stats.RecordKill(a.CurrentRound, source.ID, target.ID, source.Name, target.Name, source.OwnerID, target.OwnerID)
			}
			a.RemoveUnitFromQueue(target.ID)
			a.endlessUnitKilled(target)
			target.CurrentHP = CorpseHP
			target.CurrentShield = 0
			state.ToAll(ApplyState{IsDead: true, SetHP: new(target.CurrentHP), ToUnitID: target.ID})

			state.With(a.RecalculatePhantomAP())
		}
	}

	return
}

// snapshotParties records each player's units, in hand or on the board, in
// slot order as Stats.Parties. NewArena does it for a new match; an arena
// built from a prepared state, like a scenario, gets it when its session
// starts.
func (a *Arena) snapshotParties() {
	if a.Stats.Parties == nil {
		a.Stats.Parties = make(map[ds.ID]*party.MatchSnapshot, len(a.Players))
	}
	a.fielded = make(map[ds.ID][]*Unit, len(a.Players))

	for _, p := range a.Players {
		units := slices.Clone(p.Units)
		if a.Board != nil {
			for _, c := range a.Board.Cells.inRows() {
				if c != nil && c.Unit != nil && c.Unit.OwnerID == p.ID {
					units = append(units, c.Unit)
				}
			}
		}
		slices.SortStableFunc(units, func(x, y *Unit) int { return cmp.Compare(x.TemplateID, y.TemplateID) })

		a.fielded[p.ID] = units
		a.Stats.Parties[p.ID] = NewMatchSnapshot(units)
	}
}
