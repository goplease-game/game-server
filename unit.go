package game

import (
	"errors"
	"fmt"
	"slices"

	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/party"
)

var (
	// ErrAbilityOnCooldown indicates that the ability is currently on cooldown and cannot be used.
	ErrAbilityOnCooldown = errors.New("on cooldown")

	// ErrUnitDoNotHaveAbility indicates that the unit does not possess the requested ability.
	ErrUnitDoNotHaveAbility = errors.New("unit do not have ability")

	// ErrUnknownAbility indicates that the requested ability cannot be found or is not registered.
	ErrUnknownAbility = errors.New("unknown ability")
)

// Unit represents a single combat unit's authoritative server-side state,
// including its stats, abilities, cooldowns, and statuses.
type Unit struct {
	ID ds.ID `json:"id"`
	// TemplateID is the unit's slot in its party, 1–6. It tells a player's
	// units apart in hand and says nothing about the hero.
	TemplateID  int    `json:"template_id"`
	OwnerID     ds.ID  `json:"owner_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Portrait is a portrait key, see party.ValidPortrait.
	Portrait string `json:"portrait"`

	BaseAtk       int `json:"base_atk"`
	CurrentAtk    int `json:"current_atk"`
	BaseHP        int `json:"base_hp"`
	CurrentHP     int `json:"current_hp"`
	CurrentShield int `json:"current_shield"`
	BaseAP        int `json:"base_ap"` // Action Points
	CurrentAP     int `json:"current_ap"`
	BaseMP        int `json:"base_mp"` // Move Points
	CurrentMP     int `json:"current_mp"`

	Pos *HexCoord `json:"pos"`

	Abilities []ability.ID       `json:"abilities"`
	Cooldowns map[ability.ID]int `json:"cooldowns"`
	// ExtraCooldown is how many turns longer than others the unit waits for an ability,
	// by the ability without its level.
	ExtraCooldown map[ability.ID]int           `json:"extra_cooldown,omitempty"`
	Statuses      map[status.Type]status.Value `json:"statuses"`

	IsOpponent bool `json:"is_opponent"`
	IsDead     bool `json:"is_dead"`
	// Pet is whether the unit fights for its owner as it likes: they do not command it, and it
	// does not fight on without their others.
	Pet bool `json:"pet,omitempty"`

	PhantomAPUsedThisTurn int `json:"phantom_ap_used_this_turn"`

	// Item is what the unit carries to use in the battle, nil if nothing.
	Item *Item `json:"item,omitempty"`

	// ItemUsedThisTurn is set once the unit has used an item in its turn: it
	// may carry another by then, for the next turn.
	ItemUsedThisTurn bool `json:"item_used_this_turn,omitempty"`

	// NextItem is called with the item the unit has just used up, and returns what
	// it carries next, nil for nothing. Without it a unit has the one item.
	NextItem func(used *Item) *Item `json:"-"`

	// Learn is called with each ability the unit uses, for a hero of the
	// adventure to get better at it. It returns what has come of it; nil for a unit
	// that learns nothing.
	Learn func(used ability.ID) []Lesson `json:"-"`
	// lessons are those not given to the unit yet, see Arena.TakeLessons.
	lessons []Lesson

	// movedThisTurn is set when the unit moves itself during its turn:
	// walking, or an ability of its own that moves it. Steady Aim reads it.
	movedThisTurn bool
}

// actionPoints is what every unit gets per turn.
const actionPoints = 1

// NewUnit creates a new Unit for playerID from a unit of their party, with
// current stats initialized to their base values and no position assigned.
func NewUnit(u party.Unit, playerID ds.ID) *Unit {
	return &Unit{
		ID:                    ds.NewID(),
		TemplateID:            u.Slot,
		OwnerID:               playerID,
		Name:                  u.Name,
		Description:           u.Description,
		Portrait:              u.Portrait,
		BaseAtk:               u.ATK,
		CurrentAtk:            u.ATK,
		BaseHP:                u.HP,
		CurrentHP:             u.HP,
		CurrentShield:         0,
		BaseAP:                actionPoints,
		CurrentAP:             actionPoints,
		BaseMP:                u.MP,
		CurrentMP:             u.MP,
		Pos:                   nil,
		Abilities:             u.AbilityIDs(),
		Cooldowns:             make(map[ability.ID]int),
		Statuses:              nil,
		IsOpponent:            false,
		IsDead:                false,
		PhantomAPUsedThisTurn: 0,
	}
}

// PosVal returns the unit's position as a value type.
// Panics if the unit has not been placed on the board yet.
// Use instead of dereferencing Pos directly in handlers where
// the unit is guaranteed to be on the board.
func (u *Unit) PosVal() HexCoord {
	if u.Pos == nil {
		panic(fmt.Sprintf("unit %s has no position", u.ID))
	}
	return *u.Pos
}

// ValidateAbilityUse reports an error if the unit cannot currently use the
// given ability: if it doesn't have the ability, the ability is unknown,
// or the ability is on cooldown.
func (u *Unit) ValidateAbilityUse(id ability.ID) error {
	if !u.HasAbility(id) {
		return fmt.Errorf("%w: %s", ErrUnitDoNotHaveAbility, string(id))
	}

	ab := ability.ByID(id)
	if ab.ID == ability.Unknown {
		return fmt.Errorf("%w: %s", ErrUnknownAbility, string(id))
	}

	if ab.Cooldown == 0 {
		return nil
	}

	if !u.AbilityReady(id) {
		return fmt.Errorf("ability %s: %w", ab.ID, ErrAbilityOnCooldown)
	}

	return nil
}

// HasAbility reports whether the unit has the given ability.
func (u *Unit) HasAbility(id ability.ID) bool {
	return slices.Contains(u.Abilities, id)
}

// Passive returns the ability by which the unit has passive base: base
// itself, or one made after it. ok is false if it has none.
func (u *Unit) Passive(base ability.ID) (ab ability.Ability, ok bool) {
	for _, id := range u.Abilities {
		if id.Is(base) {
			return ability.ByID(id), true
		}
	}

	return ability.Ability{}, false
}

// cooldownOf returns how long the unit waits for ab once it has used it. An ability
// without a cooldown stays without one.
func (u *Unit) cooldownOf(ab ability.Ability) int {
	if ab.Cooldown == 0 {
		return 0
	}

	return ab.Cooldown + u.ExtraCooldown[ab.ID.Plain()]
}

// SetCooldown sets the cooldown for the given ability, removing the entry
// entirely when cd is zero.
func (u *Unit) SetCooldown(id ability.ID, cd int) {
	if u.Cooldowns == nil {
		u.Cooldowns = make(map[ability.ID]int)
	}

	if cd == 0 {
		delete(u.Cooldowns, id)
		return
	}

	u.Cooldowns[id] = cd
}

// HasStatus reports whether the unit currently has the given status type.
func (u *Unit) HasStatus(t status.Type) bool {
	_, ok := u.Statuses[t]
	return ok
}

// AddStatus applies the given status value to the unit, replacing any
// existing value for the same status type.
func (u *Unit) AddStatus(value status.Value) {
	if u.Statuses == nil {
		u.Statuses = make(map[status.Type]status.Value)
	}

	u.Statuses[value.Status.Type] = value
}

// RemoveStatus removes the given status type from the unit.
func (u *Unit) RemoveStatus(t status.Type) {
	delete(u.Statuses, t)
}

// IsEnemy reports whether the given unit belongs to a different owner.
func (u *Unit) IsEnemy(to *Unit) bool {
	return u.OwnerID != to.OwnerID
}

// IsAlly reports whether the given unit belongs to the same owner.
func (u *Unit) IsAlly(to *Unit) bool {
	return !u.IsEnemy(to)
}

// Alive reports whether the unit is still alive.
func (u *Unit) Alive() bool {
	return !u.IsDead
}

// AbilityReady reports whether the given ability is off cooldown.
func (u *Unit) AbilityReady(id ability.ID) bool {
	return u.Cooldowns[id] <= 0
}

// CanReact reports whether the unit can answer what others do with its
// passives (Cover Fire, Opportunity, auras and the like). A stunned unit can't.
func (u *Unit) CanReact() bool {
	return u.Alive() && !u.HasStatus(status.Stunned)
}

// StartingUnits creates a unit for each unit of party p, all owned by playerID.
func StartingUnits(playerID ds.ID, p party.Party) []*Unit {
	units := make([]*Unit, len(p.Units))

	for i, u := range p.Units {
		units[i] = NewUnit(u, playerID)
	}

	return units
}
