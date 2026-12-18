// Package match ...
package match

import (
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/bot"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/party"
)

// matchmakingTimeout is how long a player can wait in the queue before a bot is paired with them.
// TODO config.
const matchmakingTimeout = 15 * time.Second
const friendRoomTimeout = 10 * time.Minute

// ErrFriendRoomNotFound is returned when no room matches the given join code.
var ErrFriendRoomNotFound = errors.New("friend room not found")

// ErrFriendRoomExpired is returned when the room's join code has timed out.
var ErrFriendRoomExpired = errors.New("friend room expired")

// Callback is called when a player has been paired and an arena is ready.
type Callback func(arena *game.Arena, playerIndex int)

// friendRoom holds a waiting player in Play With Friend mode.
type friendRoom struct {
	entry queueEntry
	code  string
	at    time.Time
}

// codeAlphabet excludes visually ambiguous characters (0, O, 1, I).
const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// queueEntry holds a waiting player's ID, callback, and the time they joined the queue.
type queueEntry struct {
	playerID ds.ID
	cb       Callback
	at       time.Time
	isBot    bool
}

// Profile is the signed-in user behind a player connection.
type Profile struct {
	UserID   ds.ID
	Username string
	// Party is the party the user plays; nil means the default party.
	Party *party.Party
}

// ProfileFunc returns the signed-in user for a player, or false for guests.
type ProfileFunc func(playerID ds.ID) (Profile, bool)

// ErrSameUser is returned when a user tries to join their own friend room
// from another connection.
var ErrSameUser = errors.New("cannot play against yourself")

// Matchmaker pairs players, manages active arenas, and spawns bots for players who wait too long.
type Matchmaker struct {
	mu          sync.Mutex
	queue       []queueEntry
	arenas      sync.Map // ds.ID → *game.Arena
	playerArena sync.Map // ds.ID → *game.Arena
	notify      Callback
	profile     ProfileFunc
	playerCount atomic.Int64
	friendRooms sync.Map // string → friendRoom
}

// New creates a Matchmaker and starts the background queue watcher.
// profile tells signed-in players from guests; it may be nil.
func New(notify Callback, profile ProfileFunc) *Matchmaker {
	mm := &Matchmaker{
		notify:  notify,
		profile: profile,
	}
	go mm.watchQueue()
	return mm
}

// Enqueue adds a player to the queue, or pairs them immediately if someone is already waiting.
func (mm *Matchmaker) Enqueue(playerID ds.ID, isBot bool, cb Callback) {
	mm.mu.Lock()
	defer mm.mu.Unlock()

	// Guard against duplicate queue entries for the same player.
	for _, e := range mm.queue {
		if e.playerID == playerID {
			return
		}
	}

	// Pair with the longest-waiting player that is not the same user
	// signed in from another connection.
	opponentIdx := -1
	for i, e := range mm.queue {
		if !mm.sameUser(e.playerID, playerID) {
			opponentIdx = i
			break
		}
	}

	if opponentIdx >= 0 {
		opponent := mm.queue[opponentIdx]
		mm.queue = append(mm.queue[:opponentIdx], mm.queue[opponentIdx+1:]...)

		p1 := mm.newPlayer(opponent.playerID, mm.nameFor(opponent.isBot), 0, opponent.isBot)
		p2 := mm.newPlayer(playerID, mm.nameFor(isBot), 1, isBot)
		arena := mm.createArena(p1, p2)

		log.Printf("[match] paired %s vs %s in arena %s", opponent.playerID, playerID, arena.ID)

		go opponent.cb(arena, 0)
		go cb(arena, 1)
		return
	}

	mm.queue = append(mm.queue, queueEntry{
		playerID: playerID,
		cb:       cb,
		at:       time.Now(),
		isBot:    isBot,
	})
}

// Cancel removes a player from the queue. No-op if the player is not queued.
func (mm *Matchmaker) Cancel(playerID ds.ID) {
	mm.mu.Lock()
	defer mm.mu.Unlock()
	for i, e := range mm.queue {
		if e.playerID == playerID {
			mm.queue = append(mm.queue[:i], mm.queue[i+1:]...)
			log.Printf("[match] player %s removed from queue", playerID)
			return
		}
	}
}

// Arena returns the active arena with the given ID, or nil if not found.
func (mm *Matchmaker) Arena(arenaID ds.ID) *game.Arena {
	v, ok := mm.arenas.Load(arenaID)
	if !ok {
		return nil
	}

	return v.(*game.Arena)
}

// CloseArena removes an arena from memory once the match is over.
func (mm *Matchmaker) CloseArena(id ds.ID) {
	if ar := mm.Arena(id); ar != nil {
		for _, p := range ar.Players {
			mm.playerArena.Delete(p.ID)
		}
	}

	mm.arenas.Delete(id)
	log.Printf("[match] arena %s closed", id)
}

// ArenaByPlayerID returns the arena the given player is currently in, or nil.
func (mm *Matchmaker) ArenaByPlayerID(playerID ds.ID) *game.Arena {
	v, ok := mm.playerArena.Load(playerID)
	if !ok {
		return nil
	}

	return v.(*game.Arena)
}

// CreateFriendRoom creates a waiting room and returns its join code.
func (mm *Matchmaker) CreateFriendRoom(playerID ds.ID, cb Callback) string {
	code := mm.generateCode()
	mm.friendRooms.Store(code, friendRoom{
		entry: queueEntry{playerID: playerID, cb: cb, at: time.Now()},
		code:  code,
		at:    time.Now(),
	})
	log.Printf("[match] friend room created by %s, code %s", playerID, code)
	return code
}

// JoinFriendRoom finds the room by code and starts the game.
// Returns an error if the code is not found or has expired.
func (mm *Matchmaker) JoinFriendRoom(code string, playerID ds.ID, cb Callback) error {
	v, ok := mm.friendRooms.Load(code)
	if !ok {
		return ErrFriendRoomNotFound
	}

	room := v.(friendRoom)
	if time.Since(room.at) > friendRoomTimeout {
		mm.friendRooms.Delete(code)
		return ErrFriendRoomExpired
	}

	// Keep the room open: the owner is still waiting for someone else.
	if mm.sameUser(room.entry.playerID, playerID) {
		return ErrSameUser
	}

	mm.friendRooms.Delete(code)

	p1 := mm.newPlayer(room.entry.playerID, mm.nextPlayerName(), 0, false)
	p2 := mm.newPlayer(playerID, mm.nextPlayerName(), 1, false)
	arena := mm.createArena(p1, p2)
	arena.Friendly = true

	log.Printf("[match] friend game started: %s vs %s in arena %s (code %s)",
		room.entry.playerID, playerID, arena.ID, code)

	go room.entry.cb(arena, 0)
	go cb(arena, 1)
	return nil
}

// CancelFriendRoom removes the friend room created by playerID.
func (mm *Matchmaker) CancelFriendRoom(playerID ds.ID) {
	mm.friendRooms.Range(func(key, value any) bool {
		room := value.(friendRoom)
		if room.entry.playerID == playerID {
			mm.friendRooms.Delete(key)
			log.Printf("[match] friend room %s cancelled by %s", room.code, playerID)
			return false
		}
		return true
	})
}

// ErrAlreadyPlaying is returned when a player who is in a match asks for another.
var ErrAlreadyPlaying = errors.New("already in a match")

// StartEndless starts an endless run for the player against a bot of their
// own, with no wait in the queue. It blocks while the bot connects.
func (mm *Matchmaker) StartEndless(playerID ds.ID, cb Callback) error {
	if mm.ArenaByPlayerID(playerID) != nil {
		return ErrAlreadyPlaying
	}

	botID, err := bot.New().Connect()
	if err != nil {
		return fmt.Errorf("spawn endless bot: %w", err)
	}

	mm.startEndless(playerID, botID, cb)

	return nil
}

// watchQueue periodically checks for players who have been waiting too long and pairs them with a bot.
func (mm *Matchmaker) watchQueue() {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		mm.promoteStaleEntries()
		mm.cleanStaleFriendRooms()
	}
}

// promoteStaleEntries spawns bots for any players who have been waiting longer than matchmakingTimeout.
func (mm *Matchmaker) promoteStaleEntries() {
	mm.mu.Lock()

	now := time.Now()
	remaining := mm.queue[:0] // Re-use queue memory to perform an in-place filter.
	var toSpawn []queueEntry

	for _, e := range mm.queue {
		if now.Sub(e.at) >= matchmakingTimeout && !e.isBot {
			toSpawn = append(toSpawn, e)
		} else {
			remaining = append(remaining, e)
		}
	}
	mm.queue = remaining
	mm.mu.Unlock()

	for _, e := range toSpawn {
		b := bot.New()
		botID, err := b.Connect()
		if err != nil {
			log.Printf("[match] failed to spawn bot: %v", err)
			mm.mu.Lock()
			mm.queue = append(mm.queue, e)
			mm.mu.Unlock()
			continue
		}
		log.Printf("[match] spawned bot %s for player %s", botID, e.playerID)

		// Place the user back into the system so that the next Enqueue pass links them with the new bot instance.
		mm.mu.Lock()
		mm.queue = append(mm.queue, e)
		mm.mu.Unlock()

		mm.Enqueue(botID, true, mm.notify)
	}
}

// startEndless builds the endless arena: the player's heroes first, the
// bot's enemies second, and hands it to both.
func (mm *Matchmaker) startEndless(playerID, botID ds.ID, cb Callback) *game.Arena {
	p1 := mm.newPlayer(playerID, mm.nameFor(false), 0, false)
	p2 := mm.newPlayer(botID, mm.nameFor(true), 1, true)
	arena := mm.createArena(p1, p2)
	arena.EnableEndless()

	log.Printf("[match] endless run for %s against bot %s in arena %s", playerID, botID, arena.ID)

	go cb(arena, 0)
	go mm.notify(arena, 1)

	return arena
}

// createArena creates a new arena, registering it and both players in the lookup maps.
func (mm *Matchmaker) createArena(p1, p2 *game.Player) *game.Arena {
	arena := game.NewArena(p1, p2)
	mm.arenas.Store(arena.ID, arena)
	mm.playerArena.Store(p1.ID, arena)
	mm.playerArena.Store(p2.ID, arena)

	return arena
}

// newPlayer creates a player with the given ID and name. A signed-in user
// plays their own party; guests and bots play the default one.
func (mm *Matchmaker) newPlayer(playerID ds.ID, name string, index int, isBot bool) *game.Player {
	prof, signedIn := mm.profileOf(playerID)
	signedIn = signedIn && !isBot

	pt := party.Default()
	if signedIn && prof.Party != nil {
		pt = *prof.Party
	}

	p := game.NewPlayer(playerID, name, index, game.StartingUnits(playerID, pt))
	p.IsBot = isBot

	if signedIn {
		p.UserID = prof.UserID
		p.Name = prof.Username
	}

	return p
}

// profileOf returns the signed-in user behind playerID, if any.
func (mm *Matchmaker) profileOf(playerID ds.ID) (Profile, bool) {
	if mm.profile == nil {
		return Profile{}, false
	}

	return mm.profile(playerID)
}

// sameUser reports whether two player connections belong to the same person:
// the same connection, or the same signed-in user on two connections.
func (mm *Matchmaker) sameUser(a, b ds.ID) bool {
	if a == b {
		return true
	}

	pa, okA := mm.profileOf(a)
	pb, okB := mm.profileOf(b)

	return okA && okB && pa.UserID == pb.UserID
}

// nameFor returns a bot name or the next sequential player name.
func (mm *Matchmaker) nameFor(isBot bool) string {
	if isBot {
		return bot.PlayerName()
	}
	return mm.nextPlayerName()
}

// nextPlayerName returns the next sequential guest name, e.g. "Player 1", "Player 2".
func (mm *Matchmaker) nextPlayerName() string {
	return fmt.Sprintf("Player %d", mm.playerCount.Add(1))
}

// generateCode returns a random 6-character uppercase code from codeAlphabet.
func (mm *Matchmaker) generateCode() string {
	b := make([]byte, 6) //nolint:mnd
	for i := range b {
		b[i] = codeAlphabet[rand.IntN(len(codeAlphabet))] //nolint:gosec
	}
	return string(b)
}

// cleanStaleFriendRooms removes friend rooms that have exceeded friendRoomTimeout.
func (mm *Matchmaker) cleanStaleFriendRooms() {
	mm.friendRooms.Range(func(key, value any) bool {
		room := value.(friendRoom)
		if time.Since(room.at) > friendRoomTimeout {
			mm.friendRooms.Delete(key)
			log.Printf("[match] friend room %s expired", room.code)
		}
		return true
	})
}
