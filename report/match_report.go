// Package report sends finished match results to the content server.
package report

import (
	"time"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/party"
)

// PlayerType describes who took a seat in a match.
type PlayerType string

// Player types understood by the content server.
const (
	PlayerTypeUser  PlayerType = "user"
	PlayerTypeGuest PlayerType = "guest"
	PlayerTypeBot   PlayerType = "bot"
)

// Mode is the kind of match, as the content server ranks each on its own.
type Mode string

// Modes understood by the content server.
const (
	// ModeVersus is a match between two players, one of whom may be a bot.
	ModeVersus Mode = "versus"
	// ModeEndless is an endless run against the bot's ever-returning enemies.
	ModeEndless Mode = "endless"
)

// MatchReport is the body of POST /api/gs/matches/ on the content server.
type MatchReport struct {
	// ID is the arena ID. The content server uses it as an idempotency key,
	// so the same report can be sent again after a failure.
	ID                ds.ID          `json:"id"`
	Mode              Mode           `json:"mode"`
	Ranked            bool           `json:"ranked"`
	EndReason         game.EndReason `json:"end_reason"`
	Rounds            int            `json:"rounds"`
	GameServerVersion string         `json:"game_server_version"`
	StartedAt         time.Time      `json:"started_at"`
	EndedAt           time.Time      `json:"ended_at"`
	Players           []PlayerResult `json:"players"`
}

// PlayerResult is one participant's outcome.
type PlayerResult struct {
	PlayerType PlayerType `json:"player_type"`
	PlayerID   ds.ID      `json:"player_id"`
	UserID     ds.ID      `json:"user_id,omitzero"`
	Name       string     `json:"name"`
	Won        bool       `json:"won"`
	Score      int        `json:"score"`
	// ClientVersion is not known to the game server yet.
	ClientVersion string `json:"client_version"`
	// Party is the party the player fielded, nil if the arena has none.
	Party *party.MatchSnapshot `json:"party,omitempty"`
	// Endless is how the player's endless run went, nil for the enemies'
	// bot and for other matches.
	Endless *EndlessStats `json:"endless,omitempty"`
}

// EndlessStats is how an endless run went, as the player sees it when the
// run ends.
type EndlessStats struct {
	Kills         int `json:"kills"`
	DamageDealt   int `json:"damage_dealt"`
	DamageTaken   int `json:"damage_taken"`
	ShieldApplied int `json:"shield_applied"`
	HealingDone   int `json:"healing_done"`
}

// NewMatchReport builds a report from a finished arena.
// Arena.Stats must already be finalized.
func NewMatchReport(a *game.Arena, res game.Result) MatchReport {
	r := MatchReport{
		ID:                a.ID,
		Mode:              ModeVersus,
		Ranked:            isRanked(a),
		EndReason:         res.Reason,
		Rounds:            a.Stats.RoundNumber,
		GameServerVersion: game.Commit,
		StartedAt:         a.Stats.StartedAt,
		EndedAt:           a.Stats.EndedAt,
		Players:           make([]PlayerResult, 0, len(a.Players)),
	}

	for i, p := range a.Players {
		score := 0
		if ps, ok := a.Stats.Players[p.ID]; ok {
			score = ps.Score
		}

		r.Players = append(r.Players, PlayerResult{
			PlayerType: playerType(p),
			PlayerID:   p.ID,
			UserID:     p.UserID,
			Name:       p.Name,
			Won:        i == res.WinnerIndex,
			Score:      score,
			Party:      a.Stats.Parties[p.ID],
		})
	}

	if a.Endless != nil {
		endlessScores(&r, a)
	}

	return r
}

// endlessScores marks the report as an endless run: the heroes' player
// gets the run's score and stats, and the enemies' bot none.
func endlessScores(r *MatchReport, a *game.Arena) {
	r.Mode = ModeEndless
	st := a.EndlessState()
	for i := range r.Players {
		r.Players[i].Score = 0
		if i == 0 && st != nil {
			r.Players[i].Score = st.Score
			r.Players[i].Endless = &EndlessStats{
				Kills:         st.Kills,
				DamageDealt:   st.DamageDealt,
				DamageTaken:   st.DamageTaken,
				ShieldApplied: st.ShieldApplied,
				HealingDone:   st.HealingDone,
			}
		}
	}
}

// isRanked reports whether the match counts towards the ladder:
// a matchmaking game between two registered users.
func isRanked(a *game.Arena) bool {
	if a.Friendly || a.Endless != nil {
		return false
	}

	for _, p := range a.Players {
		if playerType(p) != PlayerTypeUser {
			return false
		}
	}

	return true
}

func playerType(p *game.Player) PlayerType {
	switch {
	case p.IsBot:
		return PlayerTypeBot
	case !p.UserID.IsNil():
		return PlayerTypeUser
	default:
		return PlayerTypeGuest
	}
}
