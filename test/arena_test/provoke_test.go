package arena_test

import (
	"testing"

	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
)

// Provoke reaches adjacent enemies only: a melee unit two cells away could
// not hit the provoker and would be stuck.
func TestProvokeReachesAdjacentEnemiesOnly(t *testing.T) {
	ar, p1, p2 := setupGame(t)

	bas := put(t, ar, p1.ID, BasID, 0, 0)
	near := put(t, ar, p2.ID, GritID, 0, 1)
	far := put(t, ar, p2.ID, SilverID, 0, 2)

	activate(ar, bas)
	useAbility(t, ar, p1.ID, ability.Provoke)

	if !near.HasStatus(status.Provoked) {
		t.Error("the adjacent enemy is not provoked")
	}
	if far.HasStatus(status.Provoked) {
		t.Error("an enemy two cells away is provoked")
	}
}
