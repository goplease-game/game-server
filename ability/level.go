package ability

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/goplease-game/game-server/ability/status"
)

// MaxLevel is the highest level of an ability of the adventure.
const MaxLevel = 10

// levelMark stands between an ability and its level in an ID, as in
// "adventure_heal@4".
const levelMark = "@"

// AtLevel returns the ID of ability id at level n, 1 to MaxLevel: ByID knows
// it as an ability of its own. Abilities of the adventure and the basic
// attacks have levels; one of the adventure without a level is at the first.
func AtLevel(id ID, n int) ID {
	return id.Plain() + levelMark + ID(strconv.Itoa(min(max(n, 1), MaxLevel)))
}

// Plain returns id without its level.
func (id ID) Plain() ID {
	plain, _, _ := strings.Cut(string(id), levelMark)
	return ID(plain)
}

// Gain is what an ability gets better by on reaching a level, over the level
// before.
type Gain struct {
	Cooldown int // in turns, below 0 to make it shorter
	Range    int
	Radius   int

	Heal      int
	HP        int
	Shield    int
	Atk       int
	Damage    int
	AltDamage int
	Bonus     int // bonus damage

	Status int // how much stronger the status it gives is
	Turns  int // how much longer it lasts; for a poison, how much stronger it is
}

// to adds g to ab.
func (g Gain) to(ab *Ability) {
	ab.Cooldown += g.Cooldown
	ab.Range += g.Range
	ab.AreaRadius += g.Radius
	ab.Effect.HealHP += g.Heal
	ab.Effect.AddHP += g.HP
	ab.Effect.AddShield += g.Shield
	ab.Effect.AddAtk += g.Atk
	ab.Effect.DealDamage += g.Damage
	ab.Effect.DealAltDamage += g.AltDamage
	ab.Effect.BonusDamage += g.Bonus
	ab.Effect.StatusValue += g.Status
	ab.Effect.StatusTurns += g.Turns
}

// leveled holds every ability that has levels at each of them, by ID with
// the level.
var leveled = atEachLevel()

func atEachLevel() map[ID]Ability {
	all := make(map[ID]Ability, len(gains)*MaxLevel)
	for id, byLevel := range gains {
		ab, ok := adventure[id]
		base := ab.Base
		if !ok { // a basic attack
			ab, base = abilities[id], id
			ab.Base = id
		}
		if base == Unknown {
			base = id
		}
		ab.Tags = tags[base]
		text := ab.Description
		for n := 1; n <= MaxLevel; n++ {
			byLevel[n].to(&ab)
			ab.ID, ab.Level = AtLevel(id, n), n
			ab.Description = describe(text, &ab)
			ab.DamageHint = damageHint(&ab)
			all[ab.ID] = ab
			if n == 1 && ok {
				ab.ID = id
				if ab.IsBasicAttack() {
					ab.Level = 0 // without a level it has none, as those of the arena
				}
				all[id] = ab
			}
		}
	}

	return all
}

// damageHint returns the hint of the damage ab deals at its level.
func damageHint(ab *Ability) string {
	ef := &ab.Effect
	switch {
	case ef.DealAltDamage > 0:
		return fmt.Sprintf("%d/%d", ef.DealDamage, ef.DealAltDamage)
	case ef.DealDamage > 0:
		return strconv.Itoa(ef.DealDamage)
	case strings.Contains(ab.DamageHint, "/"): // the bonus is there at times, as with Gang Up
		return fmt.Sprintf("%s/%s+%d", HintCurrentATK, HintCurrentATK, ef.BonusDamage)
	case strings.HasPrefix(ab.DamageHint, HintCurrentATK) && ef.BonusDamage > 0:
		return fmt.Sprintf("%s+%d", HintCurrentATK, ef.BonusDamage)
	}

	return ab.DamageHint
}

// describe fills in the words of text in braces, such as {heal}, with what
// ab has at its level. What stands in square brackets is left out if a word
// in it comes to nothing.
func describe(text string, ab *Ability) string {
	st := status.ByType(ab.Effect.ApplyStatus)
	if st == nil {
		st = &status.Status{}
	}
	words := map[string]int{
		"heal":   ab.Effect.HealHP,
		"hp":     ab.Effect.AddHP,
		"shield": ab.Effect.AddShield,
		"atk":    ab.Effect.AddAtk,
		"damage": ab.Effect.DealDamage,
		"alt":    ab.Effect.DealAltDamage,
		"bonus":  ab.Effect.BonusDamage,
		"status": st.InitialValue + ab.Effect.StatusValue,
		"more":   ab.Effect.StatusTurns,
		"turns":  st.Duration + ab.Effect.StatusTurns,
		"range":  ab.Range,
		"radius": ab.AreaRadius,
	}
	units := map[string]string{"turns": "turn", "range": "cell", "radius": "cell"}

	fill := func(part string) (out string, some bool) {
		some = true
		for word, n := range words {
			mark := "{" + word + "}"
			if !strings.Contains(part, mark) {
				continue
			}
			some = some && n != 0
			val := strconv.Itoa(n)
			if unit := units[word]; unit != "" {
				val += " " + unit
				if n != 1 {
					val += "s"
				}
			}
			part = strings.ReplaceAll(part, mark, val)
		}

		return part, some
	}

	var out strings.Builder
	for text != "" {
		before, rest, _ := strings.Cut(text, "[")
		str, _ := fill(before)
		out.WriteString(str)
		optional, after, _ := strings.Cut(rest, "]")
		if str, some := fill(optional); some {
			out.WriteString(str)
		}
		text = after
	}

	return out.String()
}
