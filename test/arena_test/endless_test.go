package arena_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
	"github.com/goplease-game/game-server/api"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/party"
)

// endlessGame sets up an endless run in play: the player's Bas against the
// enemy's Grit, the rest of both parties out of the game.
func endlessGame(t *testing.T) (ar *game.Arena, s *game.Session, bas, grit *game.Unit) {
	t.Helper()

	ar, p1, p2 := setupGame(t)
	bas = put(t, ar, p1.ID, BasID, -3, 0)
	grit = put(t, ar, p2.ID, GritID, 3, 0)
	p1.Units, p2.Units = nil, nil
	ar.EnableEndless() // Grit is the only enemy, at level 1

	ar.Phase = game.PlayPhase
	ar.DisableTurnTimer = true
	s = game.NewSessionFromSnapshot(ar)

	return ar, s, bas, grit
}

// spendPoints spends the player's upgrade points through the session, +HP
// for each living hero, which lets a waiting round go on.
func spendPoints(t *testing.T, ar *game.Arena, s *game.Session) {
	t.Helper()

	var req game.EndlessUpgradePayload
	for _, u := range ar.UnitsQueue {
		if u.OwnerID == ar.Players[0].ID && u.Alive() {
			req.Upgrades = append(req.Upgrades, game.EndlessUpgradeChoice{UnitID: u.ID, Upgrade: game.UpgradeHP})
		}
	}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	s.Handle(ar.Players[0].ID, api.EndlessUpgradeAction, data)
	if ar.Endless.Points != 0 {
		t.Fatalf("%d upgrade point(s) left after spending them", ar.Endless.Points)
	}
}

// endRound ends the turn of every unit left in the round, which starts the
// next one. Upgrade points the round waits for are spent first.
func endRound(t *testing.T, ar *game.Arena, s *game.Session) {
	t.Helper()

	if ar.Endless != nil && ar.Endless.Points > 0 {
		spendPoints(t, ar, s)
	}
	round := ar.CurrentRound
	for ar.CurrentRound == round {
		u := ar.ActingUnit()
		if u == nil {
			t.Fatal("no unit to act")
		}
		_, idx := ar.PlayerByUnitID(u.ID)
		data, err := json.Marshal(game.EndTurnPayload{UnitID: u.ID})
		if err != nil {
			t.Fatal(err)
		}
		s.Handle(ar.Players[idx].ID, api.EndTurnAction, data)
	}
}

// enemiesOf returns the living units of the second player in the queue.
func enemiesOf(ar *game.Arena) (units []*game.Unit) {
	for _, u := range ar.UnitsQueue {
		if u.OwnerID == ar.Players[1].ID && u.Alive() {
			units = append(units, u)
		}
	}

	return units
}

// weightOf returns the weight points the unit has over the endless start profile.
// A ranged unit pays for its range with a point, as in a party.
func weightOf(u *game.Unit) int {
	w := (u.BaseHP-game.EndlessStartHP)/party.HPStep + u.BaseAtk - game.EndlessStartATK + u.BaseMP - game.EndlessStartMP
	if ability.ByID(u.Abilities[0]).Requirement() == ability.AttackRanged {
		w++
	}

	return w
}

// destroyCorpse hits the corpse until it is gone from the board.
func destroyCorpse(t *testing.T, ar *game.Arena, corpse *game.Unit) {
	t.Helper()

	for range game.CorpseHP {
		ar.DamageCorpse(corpse, 1)
	}
	if ar.UnitAt(corpse.PosVal()) == corpse {
		t.Fatalf("the corpse of %s is still on the board", corpse.Name)
	}
}

// A killed enemy stays dead while its corpse lies on the board. Once the
// corpse is destroyed, the enemy comes back at the start of the next round
// one level up. The game does not end while the enemy has nobody left.
func TestEndlessEnemyComesBack(t *testing.T) {
	ar, s, bas, grit := endlessGame(t)
	weight := weightOf(grit)

	ar.CurrentRound = 2
	activate(ar, bas)
	makeCorpse(t, ar, bas, grit)

	if got := ar.CheckGameOver(); got != -1 {
		t.Fatalf("the enemy has no units: loser = %d, want none", got)
	}

	endRound(t, ar, s)
	if n := len(enemiesOf(ar)); n != 0 {
		t.Fatalf("%d enemies while Grit's corpse lies on the board, want none", n)
	}

	destroyCorpse(t, ar, grit)
	activate(ar, bas)
	drain(s.P1Events)
	endRound(t, ar, s)

	enemies := enemiesOf(ar)
	if len(enemies) != 1 {
		t.Fatalf("%d enemies after the round, want 1", len(enemies))
	}
	back := enemies[0]
	if back.ID == grit.ID || back.TemplateID != GritID || back.Name != "Grit Lv. 2" {
		t.Fatalf("the enemy back is %s (template %d), want a new Grit Lv. 2", back.Name, back.TemplateID)
	}
	if got := weightOf(back); got != weight+1 || back.CurrentHP != back.BaseHP {
		t.Errorf("Grit came back with %d/%d HP and %d weight point(s), want full HP and %d",
			back.CurrentHP, back.BaseHP, got, weight+1)
	}
	if !slices.Equal(back.Abilities, grit.Abilities) {
		t.Errorf("Grit came back with %v, want the abilities it had: %v", back.Abilities, grit.Abilities)
	}

	placed := false
	for _, m := range drain(s.P1Events) {
		if m.Action == api.UnitPlacedAction {
			placed = true
		}
	}
	if !placed {
		t.Error("the player was not told of the enemy that came back")
	}
}

// A new enemy enters on the free cell farthest from the heroes.
func TestEndlessEnemyEntersFarFromHeroes(t *testing.T) {
	ar, s, bas, grit := endlessGame(t)
	ar.CurrentRound = 2
	activate(ar, bas)
	makeCorpse(t, ar, bas, grit)
	destroyCorpse(t, ar, grit)
	endRound(t, ar, s)

	back := enemiesOf(ar)[0]
	got := back.PosVal().Distance(bas.PosVal())
	for coord, c := range ar.Board.Cells {
		if c.Unit == nil && coord.Distance(bas.PosVal()) > got {
			t.Fatalf("the enemy entered %d cells from Bas, but %v is %d away and free",
				got, coord, coord.Distance(bas.PosVal()))
		}
	}
}

// Round 6 brings an extra level-1 enemy, and the next ones every 5 rounds.
func TestEndlessReinforcement(t *testing.T) {
	ar, s, bas, grit := endlessGame(t)
	ar.CurrentRound = game.EndlessReinforceEvery
	activate(ar, bas)

	endRound(t, ar, s)
	enemies := enemiesOf(ar)
	if len(enemies) != 2 {
		t.Fatalf("%d enemies in round %d, want Grit and a reinforcement", len(enemies), ar.CurrentRound)
	}
	extra := enemies[1]
	if extra.TemplateID == grit.TemplateID || !strings.HasSuffix(extra.Name, " Lv. 1") || weightOf(extra) != 0 {
		t.Errorf("the reinforcement is %s (template %d, %d weight point(s)), want a new level-1 enemy",
			extra.Name, extra.TemplateID, weightOf(extra))
	}

	endRound(t, ar, s)
	if n := len(enemiesOf(ar)); n != 2 {
		t.Fatalf("%d enemies in round %d, want no new one", n, ar.CurrentRound)
	}
}

// endlessParty sets up an endless run in play with two heroes, Bas and
// Grit, against the enemy's Grit.
func endlessParty(t *testing.T) (ar *game.Arena, s *game.Session, bas, grit *game.Unit) {
	t.Helper()

	ar, p1, p2 := setupGame(t)
	bas = put(t, ar, p1.ID, BasID, -3, 0)
	grit = put(t, ar, p1.ID, GritID, -3, 1)
	put(t, ar, p2.ID, GritID, 3, 0)
	p1.Units, p2.Units = nil, nil
	ar.EnableEndless()

	ar.Phase = game.PlayPhase
	ar.DisableTurnTimer = true
	s = game.NewSessionFromSnapshot(ar)

	return ar, s, bas, grit
}

// upgrades asks for the upgrades of the heroes, in pairs of unit and upgrade.
func upgrades(ar *game.Arena, pairs ...any) error {
	var req game.EndlessUpgradePayload
	for i := 0; i+1 < len(pairs); i += 2 {
		req.Upgrades = append(req.Upgrades, game.EndlessUpgradeChoice{
			UnitID:  pairs[i].(*game.Unit).ID,
			Upgrade: pairs[i+1].(game.Upgrade),
		})
	}
	_, err := ar.EndlessUpgrade(ar.Players[0].ID, req)

	return err
}

// Every few rounds the player gets an upgrade point for each living hero.
func TestEndlessUpgradePointsPerHero(t *testing.T) {
	ar, s, bas, grit := endlessParty(t)

	if err := upgrades(ar, bas, game.UpgradeHP); !errors.Is(err, game.ErrNoUpgradePoints) {
		t.Fatalf("upgrade with no points: err = %v, want %v", err, game.ErrNoUpgradePoints)
	}

	ar.CurrentRound = 3
	activate(ar, bas)
	endRound(t, ar, s) // round 4: the first upgrade
	if ar.Endless.Points != 2 {
		t.Fatalf("points in round 4 = %d, want one for each of the 2 heroes", ar.Endless.Points)
	}
	if st := ar.EndlessState(); st.NextUpgradeRound != 7 {
		t.Errorf("next upgrade in round %d, want 7", st.NextUpgradeRound)
	}

	makeCorpse(t, ar, bas, grit)
	ar.CurrentRound = 6
	activate(ar, bas)
	endRound(t, ar, s) // round 7: one hero left, the unspent points are gone
	if ar.Endless.Points != 1 {
		t.Errorf("points in round 7 = %d, want 1 for the one hero left", ar.Endless.Points)
	}
}

// The player spends the points at once, one upgrade for each hero.
func TestEndlessUpgrades(t *testing.T) {
	ar, _, bas, grit := endlessParty(t)
	ar.Endless.Points = 2
	hp, atk := bas.BaseHP, grit.BaseAtk

	if err := upgrades(ar, bas, game.UpgradeHP, grit, game.UpgradeATK); err != nil {
		t.Fatal(err)
	}
	if bas.BaseHP != hp+party.HPStep || bas.CurrentHP != hp+party.HPStep {
		t.Errorf("Bas has %d/%d HP, want %d", bas.CurrentHP, bas.BaseHP, hp+party.HPStep)
	}
	if grit.BaseAtk != atk+1 || grit.CurrentAtk != atk+1 {
		t.Errorf("Grit has %d ATK, want %d", grit.BaseAtk, atk+1)
	}
	if ar.Endless.Points != 0 {
		t.Errorf("points left = %d, want 0", ar.Endless.Points)
	}
}

// The battle waits for the points at the start of the round: no unit
// acts until they are spent, and then the round goes on.
func TestEndlessWaitsForUpgrades(t *testing.T) {
	ar, s, bas, _ := endlessParty(t)
	ar.CurrentRound = 3
	activate(ar, bas)
	endRound(t, ar, s) // round 4: the points come
	drain(s.P1Events)

	acting := ar.ActingUnit()
	data, err := json.Marshal(game.EndTurnPayload{UnitID: acting.ID})
	if err != nil {
		t.Fatal(err)
	}
	_, idx := ar.PlayerByUnitID(acting.ID)
	s.Handle(ar.Players[idx].ID, api.EndTurnAction, data)
	if ar.ActingUnit() != acting {
		t.Fatal("a unit ended its turn while the points were not spent")
	}

	spendPoints(t, ar, s)
	turn := false
	for _, m := range drain(s.P1Events) {
		if m.Action == api.ActiveUnitChangedAction {
			turn = true
		}
	}
	if !turn {
		t.Error("the round did not go on once the points were spent")
	}
}

// A hero takes one upgrade at a time, every point is spent at once, and a choice that cannot be taken
// leaves every hero as it was.
func TestEndlessUpgradeAllOrNothing(t *testing.T) {
	ar, _, bas, grit := endlessParty(t)
	ar.Endless.Points = 2
	hp := bas.BaseHP

	if err := upgrades(ar, bas, game.UpgradeHP, bas, game.UpgradeATK); !errors.Is(err, game.ErrUpgradeTwice) {
		t.Errorf("two upgrades for Bas: err = %v, want %v", err, game.ErrUpgradeTwice)
	}
	grit.BaseMP = party.MaxMP
	if err := upgrades(ar, bas, game.UpgradeHP, grit, game.UpgradeMP); !errors.Is(err, game.ErrUpgradeStatAtMax) {
		t.Errorf("MP for Grit at its maximum: err = %v, want %v", err, game.ErrUpgradeStatAtMax)
	}
	if err := upgrades(ar, bas, game.UpgradeHP); !errors.Is(err, game.ErrNoUpgradePoints) {
		t.Errorf("one of two points spent: err = %v, want %v", err, game.ErrNoUpgradePoints)
	}
	if bas.BaseHP != hp || ar.Endless.Points != 2 {
		t.Errorf("after the refused upgrades Bas has %d HP and %d point(s) are left, want %d HP and 2",
			bas.BaseHP, ar.Endless.Points, hp)
	}

	ar.Endless.Points = 1
	if err := upgrades(ar, bas, game.UpgradeHP, grit, game.UpgradeHP); !errors.Is(err, game.ErrNoUpgradePoints) {
		t.Errorf("two upgrades for one point: err = %v, want %v", err, game.ErrNoUpgradePoints)
	}
}

func TestEndlessUpgradeMPCapped(t *testing.T) {
	ar, _, bas, _ := endlessGame(t)
	ar.Endless.Points = 1
	bas.BaseMP = party.MaxMP

	if err := upgrades(ar, bas, game.UpgradeMP); !errors.Is(err, game.ErrUpgradeStatAtMax) {
		t.Fatalf("MP past the maximum: err = %v, want %v", err, game.ErrUpgradeStatAtMax)
	}
}

// Only the player upgrades, and only their own heroes.
func TestEndlessUpgradeOnlyOwnHeroes(t *testing.T) {
	ar, _, bas, grit := endlessGame(t)
	ar.Endless.Points = 2

	req := game.EndlessUpgradePayload{Upgrades: []game.EndlessUpgradeChoice{{UnitID: grit.ID, Upgrade: game.UpgradeHP}}}
	_, err := ar.EndlessUpgrade(ar.Players[1].ID, req)
	if !errors.Is(err, game.ErrUpgradeNotAllowed) {
		t.Errorf("the enemy upgrades: err = %v, want %v", err, game.ErrUpgradeNotAllowed)
	}
	if err := upgrades(ar, grit, game.UpgradeHP); !errors.Is(err, game.ErrUnitNotFound) {
		t.Errorf("the player upgrades an enemy: err = %v, want %v", err, game.ErrUnitNotFound)
	}
	if err := upgrades(ar, bas, game.Upgrade("luck")); !errors.Is(err, game.ErrUnknownUpgrade) {
		t.Errorf("an unknown upgrade: err = %v, want %v", err, game.ErrUnknownUpgrade)
	}
}

// The upgrade action goes through the session, tells the player and goes
// in the log.
func TestEndlessUpgradeAction(t *testing.T) {
	ar, s, bas, _ := endlessGame(t)
	ar.Endless.Points = 1
	drain(s.P1Events)

	data, err := json.Marshal(game.EndlessUpgradePayload{
		Upgrades: []game.EndlessUpgradeChoice{{UnitID: bas.ID, Upgrade: game.UpgradeATK}},
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Handle(ar.Players[0].ID, api.EndlessUpgradeAction, data)

	var st *game.EndlessState
	logged := false
	for _, m := range drain(s.P1Events) {
		switch m.Action {
		case api.ErrorAction:
			t.Fatalf("error: %v", m.Data)
		case api.EndlessStateAction:
			st, _ = m.Data.(*game.EndlessState)
		case api.GameLogAction:
			if msg, ok := m.Data.(game.Message); ok && strings.Contains(msg.Text, "took ATK upgrade") {
				logged = true
			}
		}
	}
	if st == nil || st.Points != 0 {
		t.Fatalf("endless state after the upgrade = %+v, want 0 points", st)
	}
	if !logged {
		t.Error(`the log has no "took ATK upgrade"`)
	}
}

// Impatience does not come in an endless run: the run is meant to go long.
func TestEndlessHasNoImpatience(t *testing.T) {
	ar, s, bas, _ := endlessGame(t)
	ar.CurrentRound = game.ApplyImpatienceStatusAfterRound + 1
	activate(ar, bas)

	endRound(t, ar, s)

	for _, u := range ar.UnitsQueue {
		if u.HasStatus(status.Impatience) {
			t.Fatalf("%s got Impatience", u.Name)
		}
	}
}

// An endless run is played alone: no turn timer hurries the player.
func TestEndlessHasNoTurnTimer(t *testing.T) {
	ar := game.NewArena(game.NewPlayer(ds.NewID(), "Hero", 0, nil), game.NewPlayer(ds.NewID(), "Bot", 1, nil))
	ar.EnableEndless()

	if !ar.DisableTurnTimer {
		t.Error("an endless run has a turn timer")
	}
}

// Extra enemies stop joining once the run has EndlessMaxEnemies.
func TestEndlessEnemyCap(t *testing.T) {
	ar, s, bas, _ := endlessGame(t)

	for k := 1; k <= game.EndlessMaxEnemies; k++ {
		ar.CurrentRound = k * game.EndlessReinforceEvery
		activate(ar, bas)
		endRound(t, ar, s)
		drain(s.P1Events)
		drain(s.P2Events)

		want := min(1+k, game.EndlessMaxEnemies)
		if n := len(enemiesOf(ar)); n != want {
			t.Fatalf("%d enemies in round %d, want %d", n, ar.CurrentRound, want)
		}
	}
}

// The enemy's units in hand become the level-1 default party of the roster,
// each with only its first active ability.
func TestEndlessGeneratesEnemies(t *testing.T) {
	ar, _, p2 := setupGame(t)
	ar.EnableEndless()

	roster := game.EndlessRoster()
	if len(p2.Units) != party.Size {
		t.Fatalf("%d enemies in hand, want %d", len(p2.Units), party.Size)
	}
	for _, u := range p2.Units {
		r := roster[u.TemplateID-1].Unit
		want := []ability.ID{r.BasicAttack(), r.Abilities[party.Active1]}
		if u.Name != r.Name+" Lv. 1" || !slices.Equal(u.Abilities, want) || weightOf(u) != 0 || u.OwnerID != p2.ID {
			t.Errorf("enemy %d is %s with %d/%d/%d and %v, want %s Lv. 1 at the start profile with %v",
				u.TemplateID, u.Name, u.BaseHP, u.BaseAtk, u.BaseMP, u.Abilities, r.Name, want)
		}
	}
}

// The extra enemies are the roster units after the default party, in order.
func TestEndlessExtraEnemiesFollowRoster(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	bas := put(t, ar, p1.ID, BasID, -3, 0)
	p1.Units = nil
	ar.EnableEndless()
	ids := make([]int, 0, len(p2.Units))
	for _, u := range p2.Units {
		ids = append(ids, u.TemplateID)
	}
	var far []game.HexCoord
	for coord, c := range ar.Board.Cells {
		if c != nil && c.Unit == nil && coord.Distance(bas.PosVal()) >= 3 {
			far = append(far, coord)
		}
	}
	for i, id := range ids { // the enemy's party enters, out of the way
		put(t, ar, p2.ID, id, far[i].Q, far[i].R)
	}
	ar.Phase = game.PlayPhase
	ar.DisableTurnTimer = true
	s := game.NewSessionFromSnapshot(ar)

	roster := game.EndlessRoster()
	for k := 1; k <= 2; k++ {
		ar.CurrentRound = k * game.EndlessReinforceEvery
		activate(ar, bas)
		endRound(t, ar, s)
		drain(s.P1Events)
		drain(s.P2Events)

		enemies := enemiesOf(ar)
		last := enemies[len(enemies)-1]
		if want := roster[party.Size+k-1].Unit.Name + " Lv. 1"; last.Name != want {
			t.Errorf("round %d brought %s, want %s", ar.CurrentRound, last.Name, want)
		}
	}
}

// A corpse left alone decays in CorpseHP rounds, and its enemy comes back
// in the round it is gone.
func TestEndlessEnemyComesBackWhenCorpseDecays(t *testing.T) {
	ar, s, bas, grit := endlessGame(t)
	ar.CurrentRound = 2
	activate(ar, bas)
	makeCorpse(t, ar, bas, grit)

	for i := 1; i <= game.CorpseHP; i++ {
		activate(ar, bas)
		endRound(t, ar, s)

		want := 0
		if i == game.CorpseHP {
			want = 1
		}
		if n := len(enemiesOf(ar)); n != want {
			t.Fatalf("%d enemies in round %d, %d round(s) after Grit died, want %d", n, ar.CurrentRound, i, want)
		}
	}
	if ar.UnitAt(grit.PosVal()) == grit {
		t.Error("Grit came back while its corpse is on the board")
	}
}

// The score adds up the levels of the enemies killed and the rounds the
// heroes lasted, and the state tells how the run went.
func TestEndlessScore(t *testing.T) {
	ar, s, bas, grit := endlessGame(t)
	ar.CurrentRound = 2
	activate(ar, bas)
	makeCorpse(t, ar, bas, grit) // a level-1 kill

	st := ar.EndlessState()
	want := game.EndlessScorePerKillLevel + game.EndlessScorePerRound
	if st.Score != want || st.Kills != 1 || st.TopKillLevel != 1 || st.DamageDealt <= 0 || st.HeroesLost != 0 {
		t.Fatalf("after a level-1 kill in round 2: %+v, want score %d, 1 kill of level 1 and some damage", st, want)
	}

	destroyCorpse(t, ar, grit)
	endRound(t, ar, s) // round 3: Grit comes back at level 2
	back := enemiesOf(ar)[0]
	activate(ar, bas)
	makeCorpse(t, ar, bas, back)

	st = ar.EndlessState()
	want = 3*game.EndlessScorePerKillLevel + 2*game.EndlessScorePerRound
	if st.Score != want || st.Kills != 2 || st.TopKillLevel != 2 {
		t.Errorf("after a level-2 kill in round 3: %+v, want score %d, 2 kills, top level 2", st, want)
	}

	ar.DealDamageToUnit(back, bas, 999) // Undying Will keeps Bas up once
	makeCorpse(t, ar, back, bas)
	if st := ar.EndlessState(); st.HeroesLost != 1 {
		t.Errorf("heroes lost = %d, want 1", st.HeroesLost)
	}
}
