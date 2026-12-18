package game

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"

	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/party"
)

// Endless mode: the player holds out against the units of EndlessRoster.
// They start weak, at level 1. Every enemy that dies comes back the next
// round one level higher, and the rest of the roster joins over time. The
// player strengthens their heroes with upgrade points.
// A run ends only when the player has lost every hero.
const (
	// EndlessReinforceEvery is how many rounds pass between the extra
	// level-1 enemies, the first in round EndlessReinforceEvery+1.
	EndlessReinforceEvery = 5
	// EndlessMaxEnemies is how many enemies a run has at most, living or due
	// to come back: the whole roster.
	EndlessMaxEnemies = 8

	// EndlessUpgradeEvery is how many rounds pass between the player's
	// upgrades. An upgrade gives a point for each living hero, and each hero
	// takes one of them. The battle waits until they are spent.
	EndlessUpgradeEvery = 3

	// A run scores EndlessScorePerKillLevel for every level of every enemy
	// killed, and EndlessScorePerRound for every round the heroes lasted.
	EndlessScorePerKillLevel = 100
	EndlessScorePerRound     = 50
)

// Endless mode errors.
var (
	ErrNotEndless        = errors.New("not an endless game")
	ErrNoUpgradePoints   = errors.New("no upgrade points")
	ErrUnknownUpgrade    = errors.New("unknown upgrade")
	ErrUpgradeStatAtMax  = errors.New("stat is at its maximum")
	ErrUpgradeNotAllowed = errors.New("only the player upgrades their heroes")
	ErrUpgradeTwice      = errors.New("a hero takes one upgrade at a time")
	ErrUpgradesPending   = errors.New("spend the upgrade points first")
)

// Upgrade is what an upgrade point buys a hero.
type Upgrade string

// Upgrades a hero can take, one point each. Each raises the stat for the
// rest of the run as a weight point does in a party.
const (
	UpgradeHP  Upgrade = "hp"
	UpgradeATK Upgrade = "atk"
	UpgradeMP  Upgrade = "mp"
)

// Label returns how the upgrade reads in the game log, such as "HP".
func (u Upgrade) Label() string {
	switch u {
	case UpgradeHP:
		return "HP"
	case UpgradeATK:
		return "ATK"
	case UpgradeMP:
		return "MP"
	default:
		return string(u)
	}
}

// EndlessUpgradeChoice is the upgrade the player chose for a hero.
type EndlessUpgradeChoice struct {
	UnitID  ds.ID   `json:"unit_id"`
	Upgrade Upgrade `json:"upgrade"`
}

// EndlessUpgradePayload is sent by the player to spend their upgrade
// points: one upgrade for each hero, all at once.
type EndlessUpgradePayload struct {
	Upgrades []EndlessUpgradeChoice `json:"upgrades"`
}

// EndlessState is where an endless run stands, sent to the player whenever
// it changes: the upgrade points, the score and how the run went so far.
type EndlessState struct {
	Round            int `json:"round"`
	Points           int `json:"points"`
	NextUpgradeRound int `json:"next_upgrade_round"`

	Score int `json:"score"`
	// Kills counts the enemies killed, and TopKillLevel is the highest
	// level among them.
	Kills         int `json:"kills"`
	TopKillLevel  int `json:"top_kill_level"`
	HeroesLost    int `json:"heroes_lost"`
	DamageDealt   int `json:"damage_dealt"`
	DamageTaken   int `json:"damage_taken"`
	ShieldApplied int `json:"shield_applied"`
	HealingDone   int `json:"healing_done"`
}

// Endless holds the state of an endless run. See Arena.EnableEndless.
type Endless struct {
	// enemies are every enemy of the run, living or due to come back, by
	// template ID. An enemy never leaves: when it dies, it comes back.
	enemies map[int]*endlessEnemy
	// pending are the template IDs of the enemies due to enter at the start
	// of the next round.
	pending []int

	// Points are the player's upgrade points not spent yet: one for each
	// hero that was alive when they came.
	Points int
	// waiting is set while the battle waits for the player to spend Points.
	waiting bool

	// kills counts the enemies killed, killLevels adds up their levels and
	// topKillLevel is the highest; heroesLost counts the heroes killed.
	kills, killLevels, topKillLevel, heroesLost int

	// sent is the state the player was told last, nil before the first.
	sent *EndlessState
}

// EnableEndless makes the arena an endless run for its first player. The
// second player's units in hand are replaced by the level-1 roster units
// with their template IDs; their units already on the board stay as they
// are, as level 1.
// Phantom AP is off: an endless run is meant to be outnumbered. So is the
// turn timer: the run is played alone, there is no one to keep waiting.
// Call it before the session starts.
func (a *Arena) EnableEndless() {
	e := &Endless{enemies: make(map[int]*endlessEnemy)}
	enemy := a.Players[1]

	for _, u := range a.UnitsQueue {
		if u.OwnerID == enemy.ID {
			e.adopt(u)
		}
	}
	for i, u := range enemy.Units {
		if en := e.generate(enemy.ID, u.TemplateID); en != nil {
			enemy.Units[i] = en.spawn()
		}
	}

	a.Endless = e
	a.DisablePhantomAP = true
	a.DisableTurnTimer = true
	a.LoseOnFirstDeath = false
	a.WinAfterRounds = 0
}

// EndlessState returns where the endless run stands, or nil when the arena
// is not one.
func (a *Arena) EndlessState() *EndlessState {
	e := a.Endless
	if e == nil {
		return nil
	}

	st := &EndlessState{
		Round:            a.CurrentRound,
		Points:           e.Points,
		NextUpgradeRound: nextRoundOf(a.CurrentRound, EndlessUpgradeEvery, 1),
		Score:            e.killLevels*EndlessScorePerKillLevel + max(a.CurrentRound-1, 0)*EndlessScorePerRound,
		Kills:            e.kills,
		TopKillLevel:     e.topKillLevel,
		HeroesLost:       e.heroesLost,
	}
	if a.Stats != nil {
		if ps := a.Stats.Players[a.Players[0].ID]; ps != nil {
			st.DamageDealt = ps.DamageDealt
			st.DamageTaken = ps.DamageReceived
			st.ShieldApplied = ps.ShieldApplied
			st.HealingDone = ps.HealingReceived
		}
	}

	return st
}

// endlessUnitKilled counts the death of u for the run's score.
func (a *Arena) endlessUnitKilled(u *Unit) {
	e := a.Endless
	if e == nil {
		return
	}

	switch u.OwnerID {
	case a.Players[0].ID:
		e.heroesLost++
	case a.Players[1].ID:
		level := 1
		if en := e.enemies[u.TemplateID]; en != nil {
			level = en.level
		}
		e.kills++
		e.killLevels += level
		e.topKillLevel = max(e.topKillLevel, level)
	}
}

// nextRoundOf returns the first round after round that is offset past a
// multiple of every.
func nextRoundOf(round, every, offset int) int {
	next := (round-offset)/every*every + every + offset
	if next <= round {
		next += every
	}

	return next
}

// endlessCorpseGone notes that the corpse of u left the board, destroyed or
// decayed: an enemy goes up a level and comes back at the start of the next
// round. While its corpse lies on the board, it does not.
func (a *Arena) endlessCorpseGone(u *Unit) {
	e := a.Endless
	if e == nil || u.OwnerID != a.Players[1].ID {
		return
	}

	en := e.enemies[u.TemplateID]
	if en == nil {
		return
	}
	e.levelUp(en)
	e.pending = append(e.pending, u.TemplateID)
}

// endlessRoundStarted gives the player the upgrade points due this round
// and brings in the enemies due. Call it once the round number is up. It
// returns the enemies placed on the board, last in the queue.
func (a *Arena) endlessRoundStarted() (spawned []*Unit) {
	e := a.Endless
	if e == nil {
		return
	}

	r := a.CurrentRound
	if r > 1 && (r-1)%EndlessUpgradeEvery == 0 {
		e.Points += a.livingHeroes()
	}

	due := e.pending
	e.pending = nil
	if r > 1 && (r-1)%EndlessReinforceEvery == 0 && len(e.enemies) < EndlessMaxEnemies {
		if id, ok := e.nextRosterID(); ok {
			e.generate(a.Players[1].ID, id)
			due = append(due, id)
		}
	}

	for _, tmplID := range due {
		at, ok := a.endlessSpawnCell()
		if !ok {
			e.pending = append(e.pending, tmplID) // the board is full: next round
			continue
		}

		u := e.enemies[tmplID].spawn()
		u.Pos = &at
		a.Board.Cells[at].Unit = u
		a.UnitsQueue = append(a.UnitsQueue, u)
		spawned = append(spawned, u)
	}

	return spawned
}

// endlessSpawnCell picks the free cell where a new enemy enters: the one
// farthest from the player's nearest hero, so no hero can wait next to it.
// Ties go to a random one of them.
func (a *Arena) endlessSpawnCell() (HexCoord, bool) {
	var heroes []HexCoord
	for _, u := range a.UnitsQueue {
		if u.OwnerID == a.Players[0].ID && u.Alive() && u.Pos != nil {
			heroes = append(heroes, *u.Pos)
		}
	}

	best := -1
	var cands []HexCoord
	for coord, c := range a.Board.Cells {
		if c == nil || c.Unit != nil {
			continue
		}

		d := 0
		if len(heroes) > 0 {
			d = math.MaxInt
			for _, h := range heroes {
				d = min(d, coord.Distance(h))
			}
		}

		if d > best {
			best = d
			cands = cands[:0]
		}
		if d == best {
			cands = append(cands, coord)
		}
	}

	if len(cands) == 0 {
		return HexCoord{}, false
	}

	return cands[rand.IntN(len(cands))], true //nolint:gosec // gameplay randomness
}

// EndlessUpgrade spends all the player's upgrade points on the upgrades
// they chose, one for each of their living heroes. Either every upgrade is
// taken or, if any of them cannot be, none is.
func (a *Arena) EndlessUpgrade(playerID ds.ID, req EndlessUpgradePayload) (state ApplyStates, err error) {
	e := a.Endless
	if e == nil {
		return state, ErrNotEndless
	}
	if playerID != a.Players[0].ID {
		return state, ErrUpgradeNotAllowed
	}
	if e.Points < 1 || len(req.Upgrades) != min(e.Points, a.livingHeroes()) {
		return state, ErrNoUpgradePoints
	}

	units := make([]*Unit, len(req.Upgrades))
	for i, ch := range req.Upgrades {
		u := a.unitByID(ch.UnitID)
		if u == nil || u.OwnerID != playerID || !u.Alive() {
			return state, ErrUnitNotFound
		}
		if slices.Contains(units[:i], u) {
			return state, ErrUpgradeTwice
		}
		err = canUpgrade(u, ch.Upgrade)
		if err != nil {
			return state, err
		}
		units[i] = u
	}

	for i, ch := range req.Upgrades {
		state.With(a.upgrade(units[i], ch.Upgrade))
	}
	e.Points = 0

	return state, nil
}

// canUpgrade tells why u cannot take the upgrade, or nil if it can.
func canUpgrade(u *Unit, up Upgrade) error {
	switch up {
	case UpgradeHP, UpgradeATK:
		return nil
	case UpgradeMP:
		if u.BaseMP >= party.MaxMP {
			return ErrUpgradeStatAtMax
		}
		return nil
	default:
		return ErrUnknownUpgrade
	}
}

// upgrade gives u the upgrade, which it can take: see canUpgrade.
func (a *Arena) upgrade(u *Unit, up Upgrade) (state ApplyStates) {
	switch up {
	case UpgradeHP:
		u.BaseHP += party.HPStep
		u.CurrentHP += party.HPStep
		text := "+5 Max HP"
		state.ToAll(ApplyState{SetBaseHP: new(u.BaseHP), SetHP: new(u.CurrentHP), ShowText: &text, ToUnitID: u.ID})

	case UpgradeATK:
		u.BaseAtk++
		u.CurrentAtk++
		state.ToAll(ApplyState{ChangeAtk: new(1), SetAtk: new(u.CurrentAtk), ToUnitID: u.ID})

	case UpgradeMP:
		u.BaseMP++
		u.CurrentMP++
		state.ToAll(ApplyState{ChangeMP: new(1), SetBaseMP: new(u.BaseMP), SetMP: new(u.CurrentMP), ToUnitID: u.ID})
	}

	return state
}

// livingHeroes counts the player's living heroes.
func (a *Arena) livingHeroes() int {
	n := 0
	for _, u := range a.UnitsQueue {
		if u.OwnerID == a.Players[0].ID && u.Alive() {
			n++
		}
	}

	return n
}

// freshCopy returns a new unit like u as it enters the battle: same owner,
// stats and abilities, full HP and points, no statuses or cooldowns.
func (u *Unit) freshCopy() *Unit {
	return &Unit{
		ID:          ds.NewID(),
		TemplateID:  u.TemplateID,
		OwnerID:     u.OwnerID,
		Name:        u.Name,
		Description: u.Description,
		Portrait:    u.Portrait,
		BaseAtk:     u.BaseAtk,
		CurrentAtk:  u.BaseAtk,
		BaseHP:      u.BaseHP,
		CurrentHP:   u.BaseHP,
		BaseAP:      u.BaseAP,
		CurrentAP:   u.BaseAP,
		BaseMP:      u.BaseMP,
		CurrentMP:   u.BaseMP,
		Abilities:   slices.Clone(u.Abilities),
		Cooldowns:   make(map[ability.ID]int),
		IsOpponent:  u.IsOpponent,
	}
}
