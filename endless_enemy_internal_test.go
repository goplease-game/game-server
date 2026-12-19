package game

import (
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/party"
)

// The roster is a valid party of EndlessMaxEnemies units: no ability is
// taken twice, so the two extra units bring only abilities the default
// party lacks.
func TestEndlessRoster(t *testing.T) {
	roster := EndlessRoster()
	if len(roster) != EndlessMaxEnemies {
		t.Fatalf("the roster has %d units, want %d", len(roster), EndlessMaxEnemies)
	}

	owner := make(map[ability.ID]string)
	for i, r := range roster {
		u := r.Unit
		if u.Slot != i+1 {
			t.Errorf("%s is in slot %d, want %d", u.Name, u.Slot, i+1)
		}
		for _, p := range party.CheckUnit(&u) {
			if p.Field != "slot" { // the extra units are past the party size
				t.Errorf("%s: %s", u.Name, p)
			}
		}
		if len(r.growth) == 0 {
			t.Errorf("%s has no growth", u.Name)
		}
		for _, s := range party.Slots {
			id, ok := u.Abilities[s]
			if !ok {
				t.Errorf("%s has no %s ability", u.Name, s)
				continue
			}
			if other, taken := owner[id]; taken {
				t.Errorf("%s and %s both have %s", other, u.Name, id)
			}
			owner[id] = u.Name
		}
	}
}

// Every enemy is named and looks unlike the heroes of the default party and unlike the
// other enemies.
func TestEndlessRosterLooks(t *testing.T) {
	names := make(map[string]string)
	portraits := make(map[string]string)
	descriptions := make(map[string]string)
	for _, u := range party.Default().Units {
		names[u.Name] = u.Name
		portraits[u.Portrait] = u.Name
		descriptions[u.Description] = u.Name
	}

	for _, r := range EndlessRoster() {
		u := r.Unit
		if other, taken := names[u.Name]; taken {
			t.Errorf("%s has the name of %s", u.Name, other)
		}
		names[u.Name] = u.Name
		if n := utf8.RuneCountInString(endlessName(u.Name, 10)); n > party.MaxNameLen {
			t.Errorf("%s at level 10 is %d characters long, want at most %d", u.Name, n, party.MaxNameLen)
		}
		if other, taken := portraits[u.Portrait]; taken {
			t.Errorf("%s has the portrait %q of %s", u.Name, u.Portrait, other)
		}
		portraits[u.Portrait] = u.Name
		if other, taken := descriptions[u.Description]; taken {
			t.Errorf("%s has the description of %s", u.Name, other)
		}
		descriptions[u.Description] = u.Name
		if !party.ValidPortrait(u.Portrait) || utf8.RuneCountInString(u.Description) > party.MaxDescriptionLen {
			t.Errorf("%s has a bad portrait %q or too long a description", u.Name, u.Portrait)
		}
	}
}

// An enemy gains a weight point each level, spent as its growth says, its
// passive at level 3 and its other actives at levels 6 and 9.
func TestEndlessEnemyLevels(t *testing.T) {
	for i, r := range EndlessRoster() {
		e := &Endless{enemies: make(map[int]*endlessEnemy)}
		en := e.generate(ds.NewID(), i+1)
		u := en.tmpl

		wantMP := EndlessStartMP
		if r.Unit.AttackType == party.Ranged {
			wantMP--
		}
		if u.BaseHP != EndlessStartHP || u.BaseAtk != EndlessStartATK || u.BaseMP != wantMP {
			t.Errorf("%s starts at %d/%d/%d", u.Name, u.BaseHP, u.BaseAtk, u.BaseMP)
		}
		want := []ability.ID{r.Unit.BasicAttack(), r.Unit.Abilities[party.Active1]}
		if u.Name != r.Unit.Name+" Lv. 1" || !slices.Equal(u.Abilities, want) {
			t.Errorf("%q starts with %v, want %v", u.Name, u.Abilities, want)
		}

		t0 := *u
		for lvl := 2; lvl <= 10; lvl++ {
			e.levelUp(en)

			points := (u.BaseHP-t0.BaseHP)/party.HPStep + u.BaseAtk - t0.BaseAtk + u.BaseMP - t0.BaseMP
			if points != lvl-1 || u.BaseMP > party.MaxMP {
				t.Fatalf("%s level %d: %d/%d/%d is %d point(s) over level 1, want %d",
					r.Unit.Name, lvl, u.BaseHP, u.BaseAtk, u.BaseMP, points, lvl-1)
			}
			if u.Name != endlessName(r.Unit.Name, lvl) {
				t.Fatalf("level %d named %q", lvl, u.Name)
			}

			want := []ability.ID{r.Unit.BasicAttack(), r.Unit.Abilities[party.Active1]}
			if lvl >= EndlessSecondActiveLevel {
				want = append(want, r.Unit.Abilities[party.Active2])
			}
			if lvl >= EndlessThirdActiveLevel {
				want = append(want, r.Unit.Abilities[party.Active3])
			}
			if lvl >= EndlessPassiveLevel {
				want = append(want, r.Unit.Abilities[party.Passive])
			}
			if !slices.Equal(u.Abilities, want) {
				t.Fatalf("%s level %d has %v, want %v", r.Unit.Name, lvl, u.Abilities, want)
			}
		}
	}
}

// Two runs grow an enemy the same way.
func TestEndlessEnemyGrowthIsFixed(t *testing.T) {
	grow := func() Unit {
		e := &Endless{enemies: make(map[int]*endlessEnemy)}
		en := e.generate(ds.NewID(), 4)
		for range 7 {
			e.levelUp(en)
		}

		return *en.tmpl
	}

	a, b := grow(), grow()
	if a.BaseHP != b.BaseHP || a.BaseAtk != b.BaseAtk || a.BaseMP != b.BaseMP || !slices.Equal(a.Abilities, b.Abilities) {
		t.Errorf("one run grew %d/%d/%d %v, another %d/%d/%d %v",
			a.BaseHP, a.BaseAtk, a.BaseMP, a.Abilities, b.BaseHP, b.BaseAtk, b.BaseMP, b.Abilities)
	}
}
