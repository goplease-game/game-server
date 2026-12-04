package game

import (
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
	"github.com/goplease-game/game-server/party"
)

// NewMatchSnapshot records units as they enter a match, with their abilities
// and every status of the game in full: a unit can get a status from an
// enemy's ability or from the rules, not only from its own abilities.
// Every unit starts as survived; see Arena.FinalizeStats.
func NewMatchSnapshot(units []*Unit) *party.MatchSnapshot {
	snap := &party.MatchSnapshot{
		Units:    make([]party.MatchUnit, len(units)),
		Statuses: make(map[status.Type]status.Status, len(status.Order)),
	}

	for _, t := range status.Order {
		if st := status.ByType(t); st != nil {
			snap.Statuses[t] = *st
		}
	}

	for i, u := range units {
		mu := party.MatchUnit{
			Slot:        u.TemplateID,
			Name:        u.Name,
			Description: u.Description,
			Portrait:    u.Portrait,
			HP:          u.BaseHP,
			ATK:         u.BaseAtk,
			MP:          u.BaseMP,
			Abilities:   make([]ability.Ability, 0, len(u.Abilities)),
			Survived:    true,
		}

		for _, id := range u.Abilities {
			mu.Abilities = append(mu.Abilities, ability.ByID(id))
			if t, s, ok := party.AttackOf(id); ok {
				mu.AttackType, mu.AttackStyle = t, s
			}
		}

		snap.Units[i] = mu
	}

	return snap
}
