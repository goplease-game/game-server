package party

import (
	ab "github.com/goplease-game/game-server/ability"
)

// MaxPortraitLen is the longest portrait key.
const MaxPortraitLen = 40

// ValidPortrait reports whether key can name a portrait: 1 to
// MaxPortraitLen lowercase letters, digits, "-" and "_".
// The portraits themselves are files in the client, units/<key>.png, so
// the server does not know which exist; the client draws a default one for
// a key it lacks.
func ValidPortrait(key string) bool {
	if key == "" || len(key) > MaxPortraitLen {
		return false
	}

	for _, r := range key {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}

	return true
}

// DefaultName is the name of the built-in party. It is longer than
// MaxNameLen: players cannot rename it, so the limit does not apply.
const DefaultName = "Plug & Slay Party"

// DefaultDescription is the description of the built-in party.
const DefaultDescription = "The ones who are always here for you"

// Default returns the built-in party. Guests, new players, the bot,
// practice and the tutorial play it.
func Default() Party {
	return Party{Units: []Unit{
		{
			Slot:        1,
			Name:        "Bas",
			Description: "That guy in the hood who never lets you down.",
			Portrait:    "bas",
			AttackType:  Melee,
			AttackStyle: Physical,
			HP:          20, ATK: 1, MP: 3,
			Abilities: map[Slot]ab.ID{
				Active1: ab.Fortify,
				Active2: ab.Provoke,
				Active3: ab.ShieldBash,
				Passive: ab.UndyingWill,
			},
		},
		{
			Slot:        2,
			Name:        "Grit",
			Description: "Shows up to every fight already swinging and somehow that counts as a strategy.",
			Portrait:    "grit",
			AttackType:  Melee,
			AttackStyle: Physical,
			HP:          10, ATK: 3, MP: 3,
			Abilities: map[Slot]ab.ID{
				Active1: ab.BattleCry,
				Active2: ab.IdolihuSpin,
				Active3: ab.PowerPush,
				Passive: ab.Frenzy,
			},
		},
		{
			Slot:        3,
			Name:        "Fletch",
			Description: "Picks off the scary ones from three rooftops away.",
			Portrait:    "fletch",
			AttackType:  Ranged,
			AttackStyle: Physical,
			HP:          10, ATK: 3, MP: 2,
			Abilities: map[Slot]ab.ID{
				Active1: ab.PiercingShot,
				Active2: ab.HuntersMark,
				Active3: ab.HamstringShot,
				Passive: ab.CoverFire,
			},
		},
		{
			Slot:        4,
			Name:        "Silver",
			Description: "Slips past the main entrance, then makes someone's day very short.",
			Portrait:    "silver",
			AttackType:  Melee,
			AttackStyle: Physical,
			HP:          10, ATK: 2, MP: 4,
			Abilities: map[Slot]ab.ID{
				Active1: ab.ShadowStep,
				Active2: ab.GangUp,
				Active3: ab.Eliminate,
				Passive: ab.Opportunity,
			},
		},
		{
			Slot:        5,
			Name:        "Mist",
			Description: "Folds time and space like laundry. Do not interfere.",
			Portrait:    "mist",
			AttackType:  Ranged,
			AttackStyle: Magic,
			HP:          10, ATK: 2, MP: 3,
			Abilities: map[Slot]ab.ID{
				Active1: ab.Translocation,
				Active2: ab.TimeWarp,
				Active3: ab.Purge,
				Passive: ab.FocusField,
			},
		},
		{
			Slot:        6,
			Name:        "July",
			Description: "Loves fixing leaks, cleans up messes, and keeps everyone from dying. Sometimes.",
			Portrait:    "july",
			AttackType:  Ranged,
			AttackStyle: Magic,
			HP:          15, ATK: 1, MP: 3,
			Abilities: map[Slot]ab.ID{
				Active1: ab.Heal,
				Active2: ab.Equalize,
				Active3: ab.Purify,
				Passive: ab.BottomlessVial,
			},
		},
	}}
}
