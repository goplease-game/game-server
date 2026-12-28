package game

import (
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
	"github.com/goplease-game/game-server/ds"
)

// MoveCause is how the game log tells a unit moved, as in "Boo was pushed to 1:0".
type MoveCause string

// Move causes, by the ability that moves the unit.
const (
	MovePushed   MoveCause = "was pushed to" // Power Push
	MovePulled   MoveCause = "was pulled to" // Grappling Hook
	MoveSwapped  MoveCause = "swapped to"    // Translocation, both units
	MoveReturned MoveCause = "returned to"   // Temporal Anchor, at the end of the turn
)

// ApplyState represents a single, atomic state mutation applied to a unit or player.
// Sequential execution of these states forms the visual timeline on the client side.
type ApplyState struct {
	ToUnitID ds.ID `json:"to_unit_id,omitzero"`

	SetPhantomAP *int `json:"set_phantom_ap,omitempty"`

	SkipTurn bool    `json:"skip_turn,omitempty"`
	ShowText *string `json:"show_text,omitempty"`
	// Lesson is a skill of the unit that has got better with practice.
	Lesson string `json:"lesson,omitempty"`

	// Movement
	MoveTo *HexCoord `json:"move_to,omitempty"` // New position on the grid
	// MoveCause says in the game log why the unit moved to MoveTo. A MoveTo
	// without one is not logged: the action that caused it already says where
	// the unit went (Shadow Step).
	MoveCause MoveCause `json:"-"`

	// Delta changes used to trigger floating text or combat UI animations
	ChangeHP     *int `json:"change_hp,omitempty"`
	ChangeAP     *int `json:"change_ap,omitempty"`
	ChangeMP     *int `json:"change_mp,omitempty"`
	ChangeShield *int `json:"change_shield,omitempty"`
	ChangeAtk    *int `json:"change_atk,omitempty"`

	// Absolute values used for hard state synchronization after the animation plays
	SetHP     *int `json:"set_hp,omitempty"`
	SetBaseHP *int `json:"set_base_hp,omitempty"`
	SetAP     *int `json:"set_ap,omitempty"`
	SetMP     *int `json:"set_mp,omitempty"`
	SetBaseMP *int `json:"set_base_mp,omitempty"`
	SetShield *int `json:"set_shield,omitempty"`
	SetAtk    *int `json:"set_atk,omitempty"`

	SetCooldown *map[ability.ID]int `json:"set_cooldown,omitempty"`
	// SetAbility is an ability of the unit at its new level.
	SetAbility *ability.ID `json:"set_ability,omitempty"`

	// Statuses and effects
	IsDead        bool           `json:"is_dead,omitempty"`
	RemoveCorpse  bool           `json:"remove_corpse,omitempty"` // corpse is gone from the board
	AddStatus     *status.Type   `json:"add_status,omitempty"`
	AddStatusMeta map[string]any `json:"add_status_meta,omitempty"`
	RemoveStatus  *status.Type   `json:"remove_status,omitempty"`

	// Raised is set when a corpse is a living unit again, last in the queue, with nothing
	// left of what it had on: see Arena.raise.
	Raised bool `json:"raised,omitempty"`

	SetStatusDuration map[status.Type]int `json:"set_status_duration,omitempty"`
	// SetStatusValue is sent for a status stronger than it usually is.
	SetStatusValue map[status.Type]int `json:"set_status_value,omitempty"`
	// SetStatusGained is how much ATK a status has given by now, see status.Value.
	SetStatusGained map[status.Type]int `json:"set_status_gained,omitempty"`

	UseAbility *UseAbilityPayload `json:"use_ability,omitempty"`

	// ItemUsed is set when the unit has used up the item it carried.
	ItemUsed bool `json:"item_used,omitempty"`
	// NextItem is what it carries from then on, nil if nothing.
	NextItem *Item `json:"next_item,omitempty"`
}

// ApplyStates collects the ApplyState mutations produced by a single game
// action, split by audience: Global (broadcast to both players), Self
// (sent only to the acting player), and Opponent (sent only to the
// opponent).
type ApplyStates struct {
	Global   []ApplyState
	Self     []ApplyState
	Opponent []ApplyState
}

// ToAll appends the given states to Global, to be broadcast to both players.
func (s *ApplyStates) ToAll(ss ...ApplyState) {
	s.Global = append(s.Global, ss...)
}

// ToSelf appends the given states to Self, to be sent only to the acting player.
func (s *ApplyStates) ToSelf(ss ...ApplyState) {
	s.Self = append(s.Self, ss...)
}

// ToOpp appends the given states to Opponent, to be sent only to the opponent.
func (s *ApplyStates) ToOpp(ss ...ApplyState) {
	s.Opponent = append(s.Opponent, ss...)
}

// With merges another ApplyStates into s, appending each of its Global,
// Self, and Opponent slices.
func (s *ApplyStates) With(state ApplyStates) {
	s.Global = append(s.Global, state.Global...)
	s.Self = append(s.Self, state.Self...)
	s.Opponent = append(s.Opponent, state.Opponent...)
}

// IsEmpty reports whether there are no states to apply.
func (s *ApplyStates) IsEmpty() bool {
	return len(s.Global) == 0 && len(s.Opponent) == 0 && len(s.Self) == 0
}

// HasSkipTurn reports whether any of the Self or Global states have SkipTurn set.
func (s *ApplyStates) HasSkipTurn() bool {
	for _, st := range s.Self {
		if st.SkipTurn {
			return true
		}
	}
	for _, st := range s.Global {
		if st.SkipTurn {
			return true
		}
	}

	return false
}
