package game

import (
	"encoding/json"

	"github.com/goplease-game/game-server/api"
	"github.com/goplease-game/game-server/ds"
)

// spawnEndlessEnemies brings in the enemies of an endless run due this
// round, as if their player had placed them, and tells the player where the
// run stands. Does nothing for other matches.
func (s *Session) spawnEndlessEnemies() {
	ar := s.Arena
	if ar.Endless == nil {
		return
	}

	spawned := ar.endlessRoundStarted()
	for _, u := range spawned {
		s.unitCache[u.ID] = u
		s.broadcast(api.OutMessage{
			Action: api.UnitPlacedAction,
			Data:   PlaceUnitPayload{Coord: u.PosVal(), Unit: u},
		})

		action := LogAction{Kind: LogActionPlace, Actor: u, Coord: u.Pos}
		s.Log.LogAction(action)
	}
	s.flushEndlessState()
}

// handleEndlessUpgrade spends the player's upgrade points.
func (s *Session) handleEndlessUpgrade(playerID ds.ID, data json.RawMessage) {
	var req EndlessUpgradePayload
	err := json.Unmarshal(data, &req)
	if err != nil {
		s.sendErr(playerID, "invalid endless_upgrade payload")
		return
	}

	states, err := s.Arena.EndlessUpgrade(playerID, req)
	if err != nil {
		s.sendErr(playerID, err.Error())
		return
	}

	for _, ch := range req.Upgrades {
		if u := s.unitCache[ch.UnitID]; u != nil {
			s.Log.LogSystem(`%s took %s upgrade`, unitTag(u), ch.Upgrade.Label())
		}
	}
	s.broadcastStates(playerID, states)

	// The round waited for the points: it goes on.
	if e := s.Arena.Endless; e.waiting {
		e.waiting = false
		s.advanceGameLoop()
	}
}

// holdForEndlessUpgrades makes the battle wait, at the start of a round,
// while the player of an endless run has upgrade points to spend. It
// reports whether the battle waits.
func (s *Session) holdForEndlessUpgrades() bool {
	e := s.Arena.Endless
	if e == nil || e.Points < 1 {
		return false
	}
	e.waiting = true
	s.flushEndlessState()

	return true
}

// endlessHolds tells whether the action has to wait while the battle waits
// for the player's upgrades: anything a unit does on its turn.
func (s *Session) endlessHolds(action api.Action) bool {
	e := s.Arena.Endless
	if e == nil || !e.waiting {
		return false
	}

	switch action {
	case api.UnitPlacedAction, api.UnitMovedAction, api.EndTurnAction, api.UseAbilityAction:
		return true
	default:
		return false
	}
}

// flushEndlessState tells the player of an endless run where it stands, if
// that changed since they were last told.
func (s *Session) flushEndlessState() {
	e := s.Arena.Endless
	if e == nil {
		return
	}
	st := s.Arena.EndlessState()
	if e.sent != nil && *e.sent == *st {
		return
	}
	e.sent = st

	s.send(s.Arena.Players[0].ID, api.OutMessage{
		Action: api.EndlessStateAction,
		Data:   st,
	})
}
