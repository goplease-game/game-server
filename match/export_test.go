package match

import (
	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ds"
)

// StartEndlessWith starts an endless run against the bot already connected
// as botID, as StartEndless does once its bot connects.
func (mm *Matchmaker) StartEndlessWith(playerID, botID ds.ID, cb Callback) *game.Arena {
	return mm.startEndless(playerID, botID, cb)
}
