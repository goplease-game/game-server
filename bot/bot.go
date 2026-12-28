// Package bot ...
package bot

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"time"

	"github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/api"
	"github.com/goplease-game/game-server/config"
	"github.com/goplease-game/game-server/ds"
)

var (
	// ErrBotNoConnectedMessage indicates that the bot has no connected message available.
	ErrBotNoConnectedMessage = errors.New("bot: no connected message")
)

// replyDelay is the pause before each of the bot's own actions (placing a
// unit, starting a turn, moving, using an ability), so the player can follow
// them. Other messages are handled at once: a pause on each of them piled up
// into seconds of waiting before the bot's turn.
const replyDelay = 500 * time.Millisecond

// Bot represents an automated agent instance that connects to the game server and acts as an opponent.
type Bot struct {
	t        transport
	playerID ds.ID
	state    *gameState

	// playingUnitID is the bot's unit whose turn it is playing, if any.
	playingUnitID ds.ID

	// rng is what the bot decides by where it does not care, see Seed.
	rng *rand.Rand
	// Delay is the pause before each of its own actions, for the player to follow them.
	Delay time.Duration
}

// New instantiates and returns a pre-configured Bot runner referencing default connection addresses.
func New() *Bot {
	port := config.Get().Server.Port

	botAddr := "localhost:" + port

	// ws://localhost:port/play/.
	wsPlayEndpoint := fmt.Sprintf("ws://%s/play/", botAddr)

	return &Bot{t: newWSTransport(wsPlayEndpoint), rng: newRand(rand.Uint64()), Delay: replyDelay} //nolint:gosec // a game, not a secret
}

// NewWithSession creates a Bot that plays directly against a Session
// without any network transport.
func NewWithSession(playerID ds.ID, session *game.Session) *Bot {
	return &Bot{
		playerID: playerID,
		t:        newChanTransport(playerID, session),
		rng:      newRand(rand.Uint64()), //nolint:gosec // a game, not a secret
		Delay:    replyDelay,
	}
}

// Seed has the bot decide by seed: in the same battle against the same moves it does the
// same. Call it before the battle begins.
func (b *Bot) Seed(seed uint64) { b.rng = newRand(seed) }

func newRand(seed uint64) *rand.Rand {
	return rand.New(rand.NewPCG(seed, 0)) //nolint:gosec // a game, not a secret
}

// Connect opens a network pipeline toward the server, polls for authentication handshake tokens, and spawns processing threads.
func (b *Bot) Connect() (ds.ID, error) {
	ws := b.t.(*wsTransport)
	err := ws.c.connect(ws.url)
	if err != nil {
		return ds.NilID, fmt.Errorf("[bot] Failed to connect: %w", err)
	}

	connected := false
	// Drain the synchronous inbox channel to intercept and evaluate authorization responses.
	for msg := range b.t.Inbox() {
		if msg.Action == api.ConnectedAction {
			var payload struct {
				PlayerID ds.ID `json:"player_id"`
			}
			err := json.Unmarshal(msg.Data, &payload)
			if err != nil {
				return ds.NilID, fmt.Errorf("[bot] Failed to unmarshal connected message: %w", err)
			}
			b.playerID = payload.PlayerID

			connected = true
			break
		}
	}

	if !connected {
		return ds.NilID, ErrBotNoConnectedMessage
	}

	go b.Run()

	return b.playerID, nil
}

// Run starts the bot message processing loop.
func (b *Bot) Run() {
	for msg := range b.t.Inbox() {
		b.handle(msg)
	}
}

// PlayerName samples and yields a randomized aesthetic nickname chosen out of the predefined Richard catalog.
func PlayerName() string {
	return richardAndPerfectFamily[rand.IntN(len(richardAndPerfectFamily))] //nolint:gosec
}

// handle intercepts structural server frames and channels them over into automated strategic routine updates.
func (b *Bot) handle(msg api.InMessage) {
	switch msg.Action {
	case api.ErrorAction:
		log.Printf("[bot] server error: %s", msg.Data)

		// simply end turn to not block game-loop
		// TODO add tracer to investigate errors
		b.endTurn()

	case api.NewGameAction:
		b.handleNewGame(msg.Data)

	case api.YouWinAction, api.YouLoseAction, api.OppSurrenderedAction, api.EscapedAction:
		b.handleGameOver(msg.Action)

	case api.PlaceUnitAction:
		b.handlePlaceUnit()

	case api.PlayUnitAction:
		b.handlePlayUnit(msg.Data)

	case api.WaitingForOpponent:
		// nothing to do

	case api.UnitPlacedAction:
		b.handleOpponentUnitPlaced(msg.Data)

	case api.NewRound:
		b.handleNewRound()

	case api.UnitMovedAction:
		b.handleOpponentUnitMoved(msg.Data)

	case api.ApplyStateAction:
		b.handleApplyState(msg.Data)
	case api.OppDisconnectedAction:
		b.handleOppDisconnected()
	case api.ActiveUnitChangedAction:
		// active unit is only for visuals now
	case api.GameLogAction:
		// ignore

	default:
		log.Printf("[bot] unhandled action: %s", msg.Action)
	}
}

// reply encapsulates formatting behaviors around shipping action tokens out toward the server pipe.
func (b *Bot) reply(a api.Action, msg any) {
	b.t.send(a, msg)
}

// richardAndPerfectFamily lists the collection of stylized persona name patterns applied onto automated mock users.
// feel free to add your fancy one.
var richardAndPerfectFamily = []string{
	"Richard Go Please",
	"Richard Never Let You Go",
	"Richard The Tireless",
	"Richard Lion Poop",
	"Richard Too Slow",
	"Richard Asking For Trouble",
	"Richard Out Of Steps",
	"Richard Standing Still",
	"Richard One Cell Left",
	"Richard The Miscalculator",
	"Richard Thinking Long",
	"Richard Wrong Turn",
	"Richard No Move No Cry",
	"Richard Chicken Heart",
	"Richard Pigeon Brain",
	"Richard The Wet Pants",
	"Richard Missed Again",
	"Richard Took An Arrow To The Knee",
	"Richard Looks Rather Pale",
	"Richard Shout A Lot",
	"Richard Not A Choom",
	"Richard Never Lags",
	"Richard Cornered Himself",
	"Richard The Meatshield",
	"Richard No Plan B",
	"Richard Goat Simulator",
	"Richard The Soft Taco",
	"Richard Please Do Not Report",
	"Richard Would You Kindly",
	"Richard Praised The Sun",
	"Richard Git Gud",
	"Richard Hey You Awake",
	"Richard The Cake Is Real",
	"Richard Needs More Vespene Gas",
	"Richard Wololo",
	"Richard Finish Him Later",
	"Richard Still Alive",
	"Richard The Chicken King",
	"Richard Companion Cube",
	"Richard MissingNo",
	"Richard Pressing F",
	"Richard Trying His Best",
	"Richard Completed Tutorial",
	"Richard Estimated Poorly",
	"Richard Confidently Incorrect",
	"Richard Forgot The Objective",
	"Richard Accidentally Heroic",
	"Richard Slightly Lost",
	"Richard Looking Busy",
	"Richard Hero By Accident",
	"Richard Critical Failure",
	"Richard Failed Perception",
	"Richard Lost His Tadpole",
	"Richard Tomb Not Raider",
	"Richard Looking For The Exit",
	"Richard Cyberpsycho",
	"Richard Konpeki Survivor",
	"Richard No Silver In Hand",
	"Richard Night City Sleeper",
	"Richard Johnny Silverfoot",
	"Richard No Eddies No Cry",
	"Richard Ripperdoc Wannabe",
	"Richard Fuss Roo Dad",
	"Richard Smart Leon O",
	"Richard Can't Wash Dishes", // Sorry, Diana
	"Richard Lemon The Fruit",
	"Richard Creeper Hugger",
	"Richard Punches Trees",
	"Richard Lost In Mineshaft",
	"Richard Five Stars Instantly",
	"Richard Mission Failed Again",
	"Richard Trevor Approved",
	"Richard The Cake Is Real",
	"Richard Companion Cube Holder",
	"Richard Test Subject Error",
	"Richard Crowbar Enthusiast",
	"Richard Toss A Coin",
	"Richard Potion Misuse",
	"Richard Contract Declined",
	"Richard Dig Straight Down",
	"Richard Shotgun Diplomacy",
	"Richard Too Angry To Die",
	"Richard Found The Keycard",
	"Richard Rocket Jumped Wrong",
	"Richard Arena Survivor",
	"Richard Quad Damage Confused",
	"Richard Mephisto Farmer",
	"Richard No Town Portal",
	"Richard Needs More Minerals",
	"Richard Supply Blocked",
	"Richard Zerg Rush Victim",
	"Richard Vault Dweller",
	"Richard Critical Radiation",
	"Richard Pip Boy Broken",
}

// endTurn ends the turn of the unit the bot is playing. The server ignores it if that
// turn is already over (e.g. the unit died), so it can't end the next unit's turn.
// Does nothing when the bot isn't playing a unit.
func (b *Bot) endTurn() {
	if b.playingUnitID.IsNil() {
		return
	}

	b.reply(api.EndTurnAction, game.EndTurnPayload{UnitID: b.playingUnitID})
	b.playingUnitID = ds.NilID
}
