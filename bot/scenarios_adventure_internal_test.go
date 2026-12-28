package bot

import (
	"encoding/json"
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
	"github.com/goplease-game/game-server/api"
)

// The bot uses the abilities of the adventure, at the level a hero has them.
func TestBotUsesTheAbilitiesOfTheAdventure(t *testing.T) {
	const basic = ability.BasicMeleeAttack
	for _, c := range []struct {
		name  string
		id    ability.ID
		level int
		hp    int // of the hero, out of 20
		foe   *game.Unit
		at    game.HexCoord
	}{
		{"heals the wounded", ability.AdventureHeal, 4, 8, enemy(1, 0, 20, 1), game.HexCoord{}},
		{"purifies one at half their HP", ability.AdventurePurify, 3, 8, enemy(1, 0, 20, 1), game.HexCoord{}},
		{"poisons", ability.AdventureVenomBlade, 2, 20, enemy(1, 0, 20, 1), game.HexCoord{Q: 1}},
		{"bites with venom", ability.AdventureVenomousBite, 3, 20, enemy(1, 0, 20, 1), game.HexCoord{Q: 1}},
		{"marks the tough", ability.AdventureHuntersMark, 5, 20, enemy(1, 0, 20, 1), game.HexCoord{Q: 1}},
		{"stuns the strong", ability.AdventureShieldBash, 1, 20, enemy(1, 0, 20, 5), game.HexCoord{Q: 1}},
		{"covers the party", ability.AdventureFortify, 6, 20, enemy(1, 0, 20, 1), game.HexCoord{}},
		{"cheers the party", ability.AdventureBattleCry, 1, 20, enemy(1, 0, 20, 1), game.HexCoord{}},
		{"hits with what hurts more", ability.AdventureDisrupt, 9, 20, enemy(1, 0, 20, 1), game.HexCoord{Q: 1}},
		{"reaches the far", ability.AdventurePurge, 5, 20, enemy(5, 0, 20, 1), game.HexCoord{Q: 5}},
	} {
		id := ability.AtLevel(c.id, c.level)
		u := testUnit(botOwner, 0, 0, 20, 2, 2, ability.AtLevel(basic, 1), id)
		u.CurrentHP = c.hp
		friend := testUnit(botOwner, -1, 0, 10, 2, 2, basic)
		b := testBot(u, friend, c.foe)
		t.Run(c.name, func(t *testing.T) {
			assertUsesAt(t, b.simulateUnitTurn(u), id, c.at)
		})

		u = testUnit(botOwner, 0, 0, 20, 2, 2, basic, id)
		u.CurrentHP = c.hp
		u.SetCooldown(id, 1)
		if act := testBot(u, c.foe).simulateUnitTurn(u); act != nil && act.useAbility != nil && act.useAbility.abilityID == id {
			t.Errorf("%s: used on cooldown", c.name)
		}
	}
}

// Shadow Step is for getting to a foe, not a turn lost beside one.
func TestShadowStepIsForTheFar(t *testing.T) {
	id := ability.AtLevel(ability.AdventureShadowStep, 4)
	u := testUnit(botOwner, 0, 0, 20, 2, 2, ability.BasicMeleeAttack, id)
	near := enemy(1, 0, 20, 1)
	assertUsesAt(t, testBot(u, near).simulateUnitTurn(u), ability.BasicMeleeAttack, near.PosVal())

	u = testUnit(botOwner, 0, 0, 20, 2, 2, ability.BasicMeleeAttack, id)
	act := testBot(u, enemy(5, 0, 20, 1)).simulateUnitTurn(u)
	if act == nil || act.useAbility == nil || act.useAbility.abilityID != id {
		t.Fatalf("the hero does not step to the foe: %+v", act)
	}
}

// A place for Battle Cry that is near but behind a wall is not walked to.
func TestBestPositionCanBeWalkedTo(t *testing.T) {
	u := testUnit(botOwner, 0, 0, 20, 2, 2, ability.BasicMeleeAttack)
	b := testBot(u, testUnit(botOwner, 3, 0, 10, 2, 2), testUnit(botOwner, 3, -1, 10, 2, 2))
	nb := u.PosVal().Neighbors()
	wallOff(b, nb...)
	if at, _ := findBestPositionForAOE(b, u, 2, countAlliesInRadius); at != u.PosVal() {
		t.Fatalf("shut in, it goes to %s", at)
	}
}

// sent is a transport that only writes down what the bot does.
type sent struct{ actions []api.Action }

func (s *sent) Inbox() <-chan api.InMessage { return nil }
func (s *sent) send(a api.Action, _ any)    { s.actions = append(s.actions, a) }
func (s *sent) close()                      {}

// The bot knows where its own unit is after Shadow Step: the server tells only the opponent.
func TestShadowStepIsRemembered(t *testing.T) {
	u := testUnit(botOwner, 0, 0, 20, 2, 2, ability.AdventureBite, ability.AtLevel(ability.AdventureShadowStep, 4))
	foe := enemy(5, 0, 20, 1)
	b := testBot(u, foe)
	b.t = &sent{}
	turn, err := json.Marshal(game.PlayUnitPayload{UnitID: u.ID})
	if err != nil {
		t.Fatal(err)
	}
	b.handlePlayUnit(turn)
	if u.PosVal().Distance(foe.PosVal()) != 1 || b.state.board.Cells[u.PosVal()].Unit != u || b.state.board.Cells[game.HexCoord{}].Unit != nil {
		t.Errorf("it thinks the unit is at %s", u.PosVal())
	}
}

// A disrupted unit is refused all but its basic attack, and would lose the turn.
func TestDisruptedUnitHits(t *testing.T) {
	heal := ability.AtLevel(ability.AdventureHeal, 4)
	u := testUnit(botOwner, 0, 0, 20, 2, 2, ability.BasicMeleeAttack, heal)
	u.CurrentHP = 8
	u.Statuses = map[status.Type]status.Value{status.Disrupted: {}}
	near := enemy(1, 0, 20, 1)
	assertUsesAt(t, testBot(u, near).simulateUnitTurn(u), ability.BasicMeleeAttack, near.PosVal())
	if !u.HasAbility(heal) {
		t.Error("the unit has lost its ability for good")
	}
}
