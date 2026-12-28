package bot

import (
	"encoding/json"
	"fmt"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/api"
	"github.com/goplease-game/game-server/ds"
)

// Stepped is a bot that plays only as it is told to go on, without pauses and on
// the caller's goroutine: to play a battle over from a record of it.
type Stepped struct {
	bot *Bot
	in  <-chan api.OutMessage
}

// NewStepped returns a bot that plays against session by seed, see Bot.Seed.
// before is called before each action of the bot.
func NewStepped(playerID ds.ID, session *game.Session, seed uint64, before func(action api.Action)) *Stepped {
	b := &Bot{playerID: playerID, t: &directTransport{playerID: playerID, session: session, before: before}}
	b.Seed(seed)

	return &Stepped{bot: b, in: session.P2Events}
}

// Step has the bot handle the next message the session has sent it. It reports
// false if there is none.
func (s *Stepped) Step() (bool, error) {
	select {
	case msg, ok := <-s.in:
		if !ok {
			return false, nil
		}
		// As the messages come to any other bot, so that it knows no more.
		data, err := json.Marshal(msg.Data)
		if err != nil {
			return false, fmt.Errorf("[bot] %s: %w", msg.Action, err)
		}
		s.bot.handle(api.InMessage{Action: msg.Action, Data: data})

		return true, nil
	default:
		return false, nil
	}
}

// directTransport hands the bot's actions over to the session at once.
type directTransport struct {
	playerID ds.ID
	session  *game.Session
	before   func(action api.Action)
}

func (*directTransport) Inbox() <-chan api.InMessage { return nil }

func (t *directTransport) send(action api.Action, data any) {
	b, err := json.Marshal(data)
	if err != nil {
		fmt.Printf("[send] marshal: %s\n", err)
		return
	}
	t.before(action)
	t.session.Handle(t.playerID, action, b)
}

func (*directTransport) close() {}
