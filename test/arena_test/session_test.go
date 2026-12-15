package arena_test

import (
	"encoding/json"
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/api"
)

// drain returns all messages already queued for a player.
func drain(ch chan api.OutMessage) (msgs []api.OutMessage) {
	for {
		select {
		case m := <-ch:
			msgs = append(msgs, m)
		default:
			return
		}
	}
}

// A caster killed by a passive reaction (Cover Fire) to its own ability must still
// get the ability's states broadcast, not an error.
func TestCasterKilledByCounterAttackGetsStates(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	silver := placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	july := placeUnit(t, ar, p2.ID, JulyID, 0, 1)
	placeUnit(t, ar, p1.ID, BasID, -3, 0)
	placeUnit(t, ar, p2.ID, FletchID, 0, 3) // Cover Fire covers July

	silver.CurrentHP = 1
	ar.Phase = game.PlayPhase
	ar.DisableTurnTimer = true
	activate(ar, silver)

	s := game.NewSessionFromSnapshot(ar)

	data, err := json.Marshal(game.UseAbilityPayload{
		UnitID:    silver.ID,
		AbilityID: ability.BasicMeleeAttack,
		Target:    july.Pos,
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Handle(p1.ID, api.UseAbilityAction, data)

	if !silver.IsDead {
		t.Fatalf("test setup: expected Cover Fire to kill the caster")
	}

	var gotStates bool
	for _, m := range drain(s.P1Events) {
		switch m.Action {
		case api.ErrorAction:
			t.Errorf("unexpected error: %v", m.Data)
		case api.ApplyStateAction:
			gotStates = true
		}
	}
	if !gotStates {
		t.Errorf("expected ability states to be broadcast")
	}
}

// When the acting unit dies during its own turn, the server moves the turn on by itself,
// and a late end_turn for the dead unit must not end the next unit's turn.
func TestTurnMovesOnWhenActingUnitDies(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	silver := placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	july := placeUnit(t, ar, p2.ID, JulyID, 0, 1)
	bas := placeUnit(t, ar, p1.ID, BasID, -3, 0)
	fletch := placeUnit(t, ar, p2.ID, FletchID, 0, 3) // Cover Fire covers July

	// The next unit after Silver is the same player's: its turn must not be skipped.
	ar.UnitsQueue = []*game.Unit{silver, bas, july, fletch}

	silver.CurrentHP = 1
	ar.Phase = game.PlayPhase
	ar.DisableTurnTimer = true
	activate(ar, silver)

	s := game.NewSessionFromSnapshot(ar)

	data, err := json.Marshal(game.UseAbilityPayload{
		UnitID:    silver.ID,
		AbilityID: ability.BasicMeleeAttack,
		Target:    july.Pos,
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Handle(p1.ID, api.UseAbilityAction, data)

	if !silver.IsDead {
		t.Fatalf("test setup: expected Cover Fire to kill the caster")
	}
	if ar.ActiveUnitID != bas.ID {
		t.Fatalf("expected the turn to move on to Bas, active is %s", ar.ActiveUnitID)
	}

	var announced bool
	for _, m := range drain(s.P1Events) {
		if m.Action == api.PlayUnitAction {
			announced = true
		}
		if m.Action == api.ErrorAction {
			t.Errorf("unexpected error: %v", m.Data)
		}
	}
	if !announced {
		t.Errorf("expected play_unit for the next unit")
	}

	// A late end_turn for the dead unit (e.g. sent before the client saw it die).
	data, err = json.Marshal(game.EndTurnPayload{UnitID: silver.ID})
	if err != nil {
		t.Fatal(err)
	}
	s.Handle(p1.ID, api.EndTurnAction, data)

	if ar.ActiveUnitID != bas.ID {
		t.Fatalf("a late end_turn for a dead unit ended Bas's turn, active is %s", ar.ActiveUnitID)
	}

	// Ending Bas's own turn still works.
	data, err = json.Marshal(game.EndTurnPayload{UnitID: bas.ID})
	if err != nil {
		t.Fatal(err)
	}
	s.Handle(p1.ID, api.EndTurnAction, data)

	if ar.ActiveUnitID != july.ID {
		t.Fatalf("expected July's turn after Bas, active is %s", ar.ActiveUnitID)
	}
}

// new_game tells a player whether the opponent is a bot, and only then.
func TestNewGameSaysOpponentIsBot(t *testing.T) {
	ar, _, p2 := setupGame(t)
	p2.IsBot = true
	s := game.NewSessionFromSnapshot(ar)
	s.Start()

	for _, tc := range []struct {
		events chan api.OutMessage
		want   bool
	}{
		{events: s.P1Events, want: true},  // plays against the bot
		{events: s.P2Events, want: false}, // the bot plays against a person
	} {
		msgs := drain(tc.events)
		if len(msgs) == 0 || msgs[0].Action != api.NewGameAction {
			t.Fatalf("got %v first, want new_game", msgs)
		}
		payload, ok := msgs[0].Data.(game.NewGamePayload)
		if !ok {
			t.Fatalf("new_game data is %T", msgs[0].Data)
		}
		if payload.OpponentIsBot != tc.want {
			t.Errorf("OpponentIsBot = %v, want %v", payload.OpponentIsBot, tc.want)
		}
	}
}

// An arena with every unit already on the board has nothing to place: its
// first round is a play round, round 1, not an empty round 1 and then round 2.
func TestPreparedArenaStartsAtRoundOne(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	placeUnit(t, ar, p1.ID, SilverID, 0, 0)
	placeUnit(t, ar, p2.ID, JulyID, 0, 3)
	p1.Units, p2.Units = nil, nil // nothing left in hand
	ar.CurrentRound = 0
	ar.DisableTurnTimer = true

	s := game.NewSessionFromSnapshot(ar)
	s.Start()
	newGame, ok := drain(s.P1Events)[0].Data.(game.NewGamePayload)
	if !ok {
		t.Fatalf("first message is not new_game")
	}

	s.Handle(p1.ID, api.ReadyToPlay, nil)
	s.Handle(p2.ID, api.ReadyToPlay, nil)

	var newRounds int
	for _, m := range drain(s.P1Events) {
		if m.Action == api.NewRound {
			newRounds++
		}
	}
	// The client counts rounds from new_game's and adds one on each new_round.
	if got := newGame.Round + newRounds; got != 1 || ar.CurrentRound != 1 {
		t.Errorf("client is at round %d, server at %d; want 1 and 1", got, ar.CurrentRound)
	}
	if ar.Phase != game.PlayPhase {
		t.Errorf("phase is %v, want play", ar.Phase)
	}
}
