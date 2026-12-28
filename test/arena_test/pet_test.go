package arena_test

import "testing"

// A pet does not fight on alone: the side is beaten with the last of its others.
func TestPetDoesNotFightOnAlone(t *testing.T) {
	ar, p1, p2 := setupGame(t)
	grit := put(t, ar, p1.ID, GritID, 0, 0)
	put(t, ar, p1.ID, BasID, -1, 0).Pet = true
	july := put(t, ar, p2.ID, JulyID, 0, 1)

	if got := ar.CheckGameOver(); got != -1 {
		t.Fatalf("before any death the loser is %d, want none", got)
	}
	makeCorpse(t, ar, july, grit)
	if got := ar.CheckGameOver(); got != 0 {
		t.Errorf("loser = %d, want 0", got)
	}
}
