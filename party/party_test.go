package party_test

import (
	"strings"
	"testing"

	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/party"
)

func TestDefaultPartyIsValid(t *testing.T) {
	p := party.Default()

	if pp := p.Problems(); len(pp) != 0 {
		t.Fatalf("default party has problems: %v", pp)
	}
}

// The bot and the tutorial know the default heroes by slot (bot.BasID and
// the rest), and the client draws them by portrait: keep both in place.
func TestDefaultPartyKeepsHeroesInPlace(t *testing.T) {
	want := []struct{ name, portrait string }{
		{"Bas", "bas"},
		{"Grit", "grit"},
		{"Fletch", "fletch"},
		{"Silver", "silver"},
		{"Mist", "mist"},
		{"July", "july"},
	}

	p := party.Default()
	if len(p.Units) != len(want) {
		t.Fatalf("got %d units, want %d", len(p.Units), len(want))
	}

	for i, w := range want {
		u := p.Units[i]
		if u.Slot != i+1 || u.Name != w.name || u.Portrait != w.portrait {
			t.Errorf("unit %d: got slot %d %q (%s), want %q (%s)", i+1, u.Slot, u.Name, u.Portrait, w.name, w.portrait)
		}
	}
}

func ids(in []ability.ID) []string {
	out := make([]string, len(in))
	for i, id := range in {
		out[i] = string(id)
	}

	return out
}

func TestWeight(t *testing.T) {
	cases := []struct {
		name string
		u    party.Unit
		want int
	}{
		{"base", party.Unit{AttackType: party.Melee, HP: 15, ATK: 2, MP: 3}, 0},
		{"tank", party.Unit{AttackType: party.Melee, HP: 20, ATK: 1, MP: 3}, 0},
		{"ranger", party.Unit{AttackType: party.Ranged, HP: 10, ATK: 3, MP: 2}, 0},
		{"rogue", party.Unit{AttackType: party.Melee, HP: 10, ATK: 2, MP: 4}, 0},
		{"support", party.Unit{AttackType: party.Ranged, HP: 15, ATK: 1, MP: 3}, 0},
		{"overspent", party.Unit{AttackType: party.Ranged, HP: 15, ATK: 3, MP: 3}, 2},
		{"underspent", party.Unit{AttackType: party.Melee, HP: 5, ATK: 2, MP: 3}, -2},
	}

	for _, c := range cases {
		if got := c.u.Weight(); got != c.want {
			t.Errorf("%s: weight %d, want %d", c.name, got, c.want)
		}
	}
}

func validUnit() party.Unit {
	return party.Default().Units[0]
}

func TestCheckUnit(t *testing.T) {
	cases := []struct {
		name   string
		change func(u *party.Unit)
		field  string
	}{
		{"no name", func(u *party.Unit) { u.Name = "" }, "name"},
		{"long name", func(u *party.Unit) { u.Name = strings.Repeat("я", party.MaxNameLen+1) }, "name"},
		{"long description", func(u *party.Unit) { u.Description = strings.Repeat("a", party.MaxDescriptionLen+1) }, "description"},
		{"unknown portrait", func(u *party.Unit) { u.Portrait = "nobody" }, "portrait"},
		{"bad slot", func(u *party.Unit) { u.Slot = 7 }, "slot"},
		{"bad attack type", func(u *party.Unit) { u.AttackType = "thrown" }, "attack_type"},
		{"bad attack style", func(u *party.Unit) { u.AttackStyle = "psychic" }, "attack_style"},
		{"hp too low", func(u *party.Unit) { u.HP = 0 }, "hp"},
		{"hp off step", func(u *party.Unit) { u.HP = 17 }, "hp"},
		{"atk too low", func(u *party.Unit) { u.ATK = 0 }, "atk"},
		{"mp too high", func(u *party.Unit) { u.MP = 5 }, "mp"},
		{"unbalanced", func(u *party.Unit) { u.HP = 25 }, ""},
		{"unknown ability", func(u *party.Unit) { u.Abilities[party.Active1] = "fireball" }, "abilities.active_1"},
		{"passive in active slot", func(u *party.Unit) { u.Abilities[party.Active1] = ability.Frenzy }, "abilities.active_1"},
		{"active in passive slot", func(u *party.Unit) { u.Abilities[party.Passive] = ability.Heal }, "abilities.passive"},
		{"basic attack in a slot", func(u *party.Unit) { u.Abilities[party.Active1] = ability.BasicMeleeAttack }, "abilities.active_1"},
		{"ranged ability on melee", func(u *party.Unit) { u.Abilities[party.Active1] = ability.PiercingShot }, "abilities.active_1"},
		{"same ability twice", func(u *party.Unit) { u.Abilities[party.Active2] = ability.Fortify }, "abilities.active_2"},
		{"unknown slot", func(u *party.Unit) { u.Abilities["active_4"] = ability.Heal }, "abilities"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := validUnit()
			c.change(&u)

			pp := party.CheckUnit(&u)
			if len(pp) == 0 {
				t.Fatal("no problems found")
			}
			if pp[0].Field != c.field {
				t.Errorf("problem %q, want field %q", pp[0], c.field)
			}
		})
	}

	t.Run("valid unit", func(t *testing.T) {
		u := validUnit()
		if pp := party.CheckUnit(&u); len(pp) != 0 {
			t.Errorf("unexpected problems: %v", pp)
		}
	})

	t.Run("empty ability slots are fine", func(t *testing.T) {
		u := validUnit()
		u.Abilities = nil
		if pp := party.CheckUnit(&u); len(pp) != 0 {
			t.Errorf("unexpected problems: %v", pp)
		}
	})
}

func TestSanitize(t *testing.T) {
	u := party.Unit{
		Name:        "  Bas ",
		AttackType:  party.Melee,
		AttackStyle: party.Magic,
		Abilities:   map[party.Slot]ability.ID{party.Active1: "", party.Passive: ability.Frenzy},
	}
	u.Sanitize()

	if u.Name != "Bas" {
		t.Errorf("name %q", u.Name)
	}
	if u.AttackStyle != party.Physical {
		t.Errorf("melee style %q, want physical", u.AttackStyle)
	}
	if _, ok := u.Abilities[party.Active1]; ok || len(u.Abilities) != 1 {
		t.Errorf("abilities %v", u.Abilities)
	}

	r := party.Unit{AttackType: party.Ranged}
	r.Sanitize()
	if r.AttackStyle != party.Physical {
		t.Errorf("ranged default style %q, want physical", r.AttackStyle)
	}
}

func TestBasicAttack(t *testing.T) {
	cases := []struct {
		t    party.AttackType
		s    party.AttackStyle
		want ability.ID
	}{
		{party.Melee, party.Physical, ability.BasicMeleeAttack},
		{party.Ranged, party.Physical, ability.BasicRangeAttack},
		{party.Ranged, party.Magic, ability.BasicMagicAttack},
	}

	for _, c := range cases {
		u := party.Unit{AttackType: c.t, AttackStyle: c.s}
		if got := u.BasicAttack(); got != c.want {
			t.Errorf("%s/%s: %s, want %s", c.t, c.s, got, c.want)
		}
	}
}

func TestProblems(t *testing.T) {
	t.Run("empty party", func(t *testing.T) {
		p := party.Party{}
		if got := len(p.Problems()); got != party.Size {
			t.Errorf("%d problems, want one per empty slot (%d)", got, party.Size)
		}
	})

	t.Run("empty ability slot", func(t *testing.T) {
		p := party.Default()
		delete(p.Units[2].Abilities, party.Passive)

		pp := p.Problems()
		if len(pp) != 1 || pp[0].Slot != 3 || pp[0].Field != "abilities.passive" {
			t.Errorf("problems %v", pp)
		}
	})

	t.Run("ability taken twice", func(t *testing.T) {
		p := party.Default()
		p.Units[4].Abilities[party.Active1] = ability.Fortify

		pp := p.Problems()
		if len(pp) != 1 || pp[0].Slot != 5 || !strings.Contains(pp[0].Message, "taken by unit 1") {
			t.Errorf("problems %v", pp)
		}
		if p.AbilityTakenBy(ability.Fortify, 5) != 1 {
			t.Error("AbilityTakenBy should find unit 1")
		}
		if p.AbilityTakenBy(ability.Heal, 6) != 0 {
			t.Error("AbilityTakenBy should skip the unit itself")
		}
	})

	t.Run("two units in one slot", func(t *testing.T) {
		p := party.Default()
		p.Units[1].Slot = 1

		if p.Valid() {
			t.Error("party should not be valid")
		}
	})
}
