package game

import (
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ds"
)

// NewGamePayload is sent to the client when a new match starts, containing
// the initial board, player, and match configuration.
type NewGamePayload struct {
	ArenaID                    ds.ID      `json:"arena_id"`
	Phase                      RoundPhase `json:"phase"`
	Board                      *Board     `json:"board"`
	Queue                      []*Unit    `json:"queue,omitempty"`
	Player                     *Player    `json:"player"`
	Opponent                   string     `json:"opponent"`
	TurnTimeSeconds            int        `json:"turn_time_seconds"`
	MaxPhantomAPPerUnitPerTurn int        `json:"max_phantom_ap_per_unit_per_turn"`
	Round                      int        `json:"round"`
	// ActiveUnitID is the unit whose turn it is; set when a player rejoins
	// a match in play.
	ActiveUnitID ds.ID `json:"active_unit_id,omitzero"`
	// RejoinToken lets this player get back into the match after the
	// connection drops: see RejoinMatchPayload. Keep it secret.
	RejoinToken string `json:"rejoin_token,omitempty"`
	// OpponentIsBot is set when the opponent is computer-controlled, so the
	// client can mark the bot as one.
	OpponentIsBot bool `json:"opponent_is_bot,omitempty"`
	// Endless is set, for the player, when the match is an endless run.
	Endless *EndlessState `json:"endless,omitempty"`
}

// RejoinMatchPayload is sent by a client to get back into a match it lost
// the connection to. Abandon leaves the match instead: the player loses.
type RejoinMatchPayload struct {
	Token   string `json:"token"`
	Abandon bool   `json:"abandon,omitempty"`
}

// PlaceUnitPayload is the payload for placing a unit on the board at a specific coordinate.
type PlaceUnitPayload struct {
	Coord HexCoord `json:"coord"`
	Unit  *Unit    `json:"unit"`
}

// UnitPlacedPayload is the payload broadcast when a unit is placed on the board.
type UnitPlacedPayload struct {
	Coord      HexCoord `json:"coord"`
	TemplateID int      `json:"template_id"`
}

// UnitMovedPayload is the payload broadcast when a unit moves to a new coordinate.
type UnitMovedPayload struct {
	Coord  HexCoord `json:"coord"`
	UnitID ds.ID    `json:"unit_id"`
}

// PlayUnitPayload is the payload for playing a unit from hand onto the board.
type PlayUnitPayload struct {
	UnitID ds.ID `json:"unit_id"`
}

// UseAbilityPayload is the payload for requesting that a unit use an ability,
// optionally targeting a specific hex coordinate.
type UseAbilityPayload struct {
	UnitID    ds.ID      `json:"unit_id"`
	AbilityID ability.ID `json:"ability_id"`
	Target    *HexCoord  `json:"target,omitempty"`
}

// EndTurnPayload is the optional payload for ending a turn. UnitID names the unit
// whose turn the player means to end, so an end_turn that arrives after the turn
// has already moved on (e.g. the unit died) is ignored instead of ending the next one.
type EndTurnPayload struct {
	UnitID ds.ID `json:"unit_id,omitzero"`
}

// ActiveUnitChangedPayload is the payload broadcast when the active unit changes.
type ActiveUnitChangedPayload struct {
	UnitID ds.ID `json:"unit_id"`
}
