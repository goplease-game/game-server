package game

import (
	"fmt"
	"slices"

	ab "github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/party"
)

// The enemies of an endless run are always the same: the default party and
// two more units with abilities the default party lacks, the units of
// EndlessRoster. The run starts with the default party; the other two join
// as the extra enemies, in roster order.
//
// An enemy starts at level 1 with a little less than a party unit has:
// EndlessStartHP, EndlessStartATK and EndlessStartMP, two weight points
// under the base profile, and only its first active ability. A ranged one
// pays for its range with one MP. Each level after the first adds one weight
// point, spent as the unit's growth says, and some levels add the next of
// its abilities. Nothing about an enemy is random: a run can be compared
// with another.
const (
	EndlessStartHP  = 10
	EndlessStartATK = 2
	EndlessStartMP  = 2

	// EndlessPassiveLevel is the level an enemy gets its passive ability at,
	// and EndlessSecondActiveLevel and EndlessThirdActiveLevel the levels of
	// its second and third active ones.
	EndlessPassiveLevel      = 3
	EndlessSecondActiveLevel = 6
	EndlessThirdActiveLevel  = 9
)

// endlessStat is a stat an enemy's level-up point goes to.
type endlessStat int

const (
	growHP endlessStat = iota
	growATK
	growMP
)

// EndlessRosterUnit is one unit of the endless roster.
type EndlessRosterUnit struct {
	// Unit gives the unit's look, attack and abilities. Its stats are not
	// used: an enemy starts from the endless start profile.
	Unit party.Unit
	// growth lists where the unit's level-up points go, over and over. A
	// point for MP at its maximum goes to HP.
	growth []endlessStat
}

// EndlessRoster returns the units an endless run is fought against, by
// template ID: the unit with template ID n is the n-th.
func EndlessRoster() []EndlessRosterUnit {
	def := party.Default().Units
	growth := map[string][]endlessStat{
		"Bas":    {growHP, growHP, growMP, growHP, growATK},
		"Grit":   {growATK, growHP, growHP},
		"Fletch": {growATK, growHP, growHP},
		"Silver": {growMP, growATK, growHP, growHP},
		"Mist":   {growHP, growATK, growMP, growHP},
		"July":   {growHP, growMP, growHP, growATK},
	}

	// The enemy's default party has names and looks of its own, so a player
	// who plays the default party tells their heroes from the enemies.
	looks := map[string]struct{ name, portrait, description string }{
		"Bas":    {"Bulwark", "closed-barbute", "Holds the line for the other side, and the other side never runs out."},
		"Grit":   {"Gore", "horned-helm", "Swings first, asks nothing, and comes back swinging harder."},
		"Fletch": {"Sylra", "elf-helmet", "Has a name written on every arrow, and yours are next on the list."},
		"Silver": {"Shade", "ninja-mask", "Already behind you. Was behind you last round too."},
		"Mist":   {"Vex", "wizard-face", "Rewinds the fight whenever it goes badly. Badly for them."},
		"July":   {"Nefra", "cleopatra", "Patches the enemy up faster than you knock them down, and enjoys every minute."},
	}

	roster := make([]EndlessRosterUnit, 0, len(def)+2)
	for _, u := range def {
		g := growth[u.Name]
		if l, ok := looks[u.Name]; ok {
			u.Name, u.Portrait, u.Description = l.name, l.portrait, l.description
		}
		roster = append(roster, EndlessRosterUnit{Unit: u, growth: g})
	}

	return append(roster,
		EndlessRosterUnit{
			Unit: party.Unit{
				Slot:        len(def) + 1,
				Name:        "Nettle",
				Description: "Fights dirty, runs fast and never gets tired of picking on the weak ones.",
				Portrait:    "goblin-head",
				AttackType:  party.Melee,
				AttackStyle: party.Physical,
				HP:          15, ATK: 3, MP: 2,
				Abilities: map[party.Slot]ab.ID{
					party.Active1: ab.VenomBlade,
					party.Active2: ab.Haste,
					party.Active3: ab.Disrupt,
					party.Passive: ab.Executioner,
				},
			},
			growth: []endlessStat{growMP, growHP, growATK, growHP},
		},
		EndlessRosterUnit{
			Unit: party.Unit{
				Slot:        len(def) + 2,
				Name:        "Fuse",
				Description: "Hooks you in, blows you up, and calls it teamwork.",
				Portrait:    "eyepatch",
				AttackType:  party.Ranged,
				AttackStyle: party.Physical,
				HP:          10, ATK: 3, MP: 2,
				Abilities: map[party.Slot]ab.ID{
					party.Active1: ab.GrapplingHook,
					party.Active2: ab.Fireball,
					party.Active3: ab.CorpseExplosion,
					party.Passive: ab.SteadyAim,
				},
			},
			growth: []endlessStat{growATK, growHP, growHP, growMP},
		},
	)
}

// endlessEnemy is one enemy of an endless run, across its deaths.
type endlessEnemy struct {
	// tmpl is the unit as it enters the board next time.
	tmpl   *Unit
	roster EndlessRosterUnit
	level  int
}

// spawn returns a new unit of the enemy, ready to enter the battle.
func (en *endlessEnemy) spawn() *Unit {
	return en.tmpl.freshCopy()
}

// endlessName returns the name of an enemy at a level.
func endlessName(name string, level int) string {
	return fmt.Sprintf("%s Lv. %d", name, level)
}

// rosterUnit returns the roster unit with the template ID, or false if the
// roster has none.
func rosterUnit(tmplID int) (EndlessRosterUnit, bool) {
	roster := EndlessRoster()
	if tmplID < 1 || tmplID > len(roster) {
		return EndlessRosterUnit{}, false
	}

	return roster[tmplID-1], true
}

// adopt takes u, a unit on the board, as a level-1 enemy of the run, as it
// is. It grows as the roster unit with its template ID does, if any.
func (e *Endless) adopt(u *Unit) {
	r, _ := rosterUnit(u.TemplateID)
	r.Unit.Name = u.Name
	e.enemies[u.TemplateID] = &endlessEnemy{tmpl: u.freshCopy(), roster: r, level: 1}
}

// generate brings the roster unit with the template ID into the run as a
// level-1 enemy of the player ownerID. It returns nil if the roster has no
// such unit.
func (e *Endless) generate(ownerID ds.ID, tmplID int) *endlessEnemy {
	r, ok := rosterUnit(tmplID)
	if !ok {
		return nil
	}

	pu := r.Unit
	pu.HP, pu.ATK, pu.MP = EndlessStartHP, EndlessStartATK, EndlessStartMP
	if pu.AttackType == party.Ranged {
		pu.MP-- // the range costs a weight point
	}
	pu.Abilities = map[party.Slot]ab.ID{party.Active1: r.Unit.Abilities[party.Active1]}

	u := NewUnit(pu, ownerID)
	u.Name = endlessName(pu.Name, 1)
	en := &endlessEnemy{tmpl: u, roster: r, level: 1}
	e.enemies[tmplID] = en

	return en
}

// nextRosterID returns the template ID of the first roster unit not in the
// run yet, or false if they all are.
func (e *Endless) nextRosterID() (int, bool) {
	for i := range EndlessRoster() {
		if _, in := e.enemies[i+1]; !in {
			return i + 1, true
		}
	}

	return 0, false
}

// levelUp raises the enemy one level: one more weight point, and the
// ability its new level brings.
func (e *Endless) levelUp(en *endlessEnemy) {
	en.level++
	t := en.tmpl
	t.Name = endlessName(en.roster.Unit.Name, en.level)

	stat := growHP
	if g := en.roster.growth; len(g) > 0 {
		stat = g[(en.level-2)%len(g)]
	}
	switch {
	case stat == growATK:
		t.BaseAtk++
	case stat == growMP && t.BaseMP < party.MaxMP:
		t.BaseMP++
	default:
		t.BaseHP += party.HPStep
	}

	slot := map[int]party.Slot{
		EndlessPassiveLevel:      party.Passive,
		EndlessSecondActiveLevel: party.Active2,
		EndlessThirdActiveLevel:  party.Active3,
	}[en.level]
	id, ok := en.roster.Unit.Abilities[slot]
	if slot == "" || !ok || slices.Contains(t.Abilities, id) {
		return
	}

	// Actives go before the passive, as the slots are ordered.
	at := len(t.Abilities)
	if slot != party.Passive {
		for i, have := range t.Abilities {
			if ab.ByID(have).Kind() == ab.KindPassive {
				at = i
				break
			}
		}
	}
	t.Abilities = slices.Insert(t.Abilities, at, id)
}
