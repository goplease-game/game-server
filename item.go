package game

import (
	"errors"

	"github.com/goplease-game/game-server/ds"
)

var (
	// ErrNoItem indicates that the acting unit carries no item to use.
	ErrNoItem = errors.New("no item to use")

	// ErrItemWasted indicates that the item would do nothing now.
	ErrItemWasted = errors.New("already at full health")

	// ErrItemUsed indicates that the unit has used an item this turn already.
	ErrItemUsed = errors.New("one item a turn")
)

// Item is a thing a unit carries into a battle to use up in it. Only
// battles set up by the client, such as the dungeon crawl's, have them.
type Item struct {
	// ID names the item for the client, which knows its looks.
	ID   string `json:"id"`
	Name string `json:"name"`
	// HealPercent is how much HP the item gives back, in percent of the
	// unit's base HP, rounded up.
	HealPercent int `json:"heal_percent,omitempty"`
}

// UseItem has the acting unit use up the item it carries, on itself. It
// takes no AP, and does not end the turn. What the unit carries next, if anything,
// is for its later turns.
func (a *Arena) UseItem(playerID ds.ID) (state ApplyStates, err error) {
	u := a.ActingUnit()
	if u == nil {
		return ApplyStates{}, ErrNoActingUnit
	}
	if u.OwnerID != playerID {
		return ApplyStates{}, ErrNotYourTurn
	}
	if u.Item == nil {
		return ApplyStates{}, ErrNoItem
	}
	if u.ItemUsedThisTurn {
		return ApplyStates{}, ErrItemUsed
	}
	if u.CurrentHP >= u.BaseHP {
		return ApplyStates{}, ErrItemWasted
	}

	it := u.Item
	u.Item, u.ItemUsedThisTurn = nil, true
	if u.NextItem != nil {
		u.Item = u.NextItem(it)
	}
	state.ToAll(ApplyState{ItemUsed: true, NextItem: u.Item, ToUnitID: u.ID})
	state.With(healUnit(a, u, (u.BaseHP*it.HealPercent+99)/100)) //nolint:mnd // percent, rounded up

	return state, nil
}
