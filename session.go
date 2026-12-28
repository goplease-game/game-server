// Package game provides core game logic
package game

import (
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
	"github.com/goplease-game/game-server/api"
	"github.com/goplease-game/game-server/ds"
)

// Event is an outbound message from a Session directed at a specific player.
type Event struct {
	PlayerID ds.ID
	Msg      api.OutMessage
}

// Session runs a self-contained game between two players without any
// network, hub, or matchmaking dependencies.
type Session struct {
	Arena      *Arena
	P1Events   chan api.OutMessage
	P2Events   chan api.OutMessage
	unitCache  map[ds.ID]*Unit
	Log        *Log
	timers     map[ds.ID]*time.Timer
	OnGameOver func(Result)

	// OnAction, if set, is called with each action before it is handled, refused
	// ones too, but not with those that only show the player is there. It is
	// called one action at a time, and must not call the session.
	OnAction func(playerID ds.ID, action api.Action, data json.RawMessage)

	// IdleAfter is how long the player the game waits for may do nothing
	// before the game log says they are idling.
	IdleAfter time.Duration

	// waitingOn is the player whose move the game waits for, nil when none.
	waitingOn ds.ID
	// idleTimer fires when waitingOn has done nothing for IdleAfter.
	idleTimer *time.Timer
	// idle marks the players the game log last reported as idling.
	idle map[ds.ID]bool

	// closed is set by Close: the event channels are closed and nothing
	// may be sent or scheduled any more.
	closed bool

	// started is set once both players are ready and the game loop runs.
	started bool

	// ReconnectGrace is how long a player who dropped the connection has to
	// rejoin before the match ends in the opponent's favour. Zero or less
	// ends the match at once.
	ReconnectGrace time.Duration
	// away holds the players who dropped the connection, with the timer
	// that ends the match if they do not rejoin in time.
	away map[ds.ID]*time.Timer
	// rejoinTokens are the players' secret keys to rejoin, by player index.
	rejoinTokens [2]string
	// catchingUp holds the players who rejoined and whose client is not
	// ready yet: they get the game log once it is, all of it in order.
	catchingUp map[ds.ID]bool

	mu sync.Mutex
}

// EndReason describes how a match ended.
type EndReason string

const (
	// EndReasonNormal means one side lost all of its units.
	EndReasonNormal EndReason = "normal"
	// EndReasonSurrender means a player surrendered.
	EndReasonSurrender EndReason = "surrender"
	// EndReasonDisconnect means a player dropped the connection.
	EndReasonDisconnect EndReason = "disconnect"
	// EndReasonEscape means the first player got away: nobody has won.
	EndReasonEscape EndReason = "escape"
)

// Result is passed to Session.OnGameOver when a match ends.
type Result struct {
	// WinnerIndex is the index of the winner in Arena.Players, -1 if nobody won.
	WinnerIndex int
	Reason      EndReason
}

// NewSession creates a Session for the given players and starts the
// placement phase by notifying both players of the initial game state.
func NewSession(p1, p2 *Player) *Session {
	s := NewSessionFromSnapshot(NewArena(p1, p2))
	s.Start()
	return s
}

// NewSessionFromSnapshot creates a Session from a pre-configured Arena.
// Unlike NewSession, it does not send new_game automatically — call Start() when ready.
func NewSessionFromSnapshot(arena *Arena) *Session {
	if arena.UnitsPerPlacementPhase == 0 {
		arena.UnitsPerPlacementPhase = UnitsPerPlacementPhase
	}
	// An arena with every unit already on the board has no placement round:
	// it stays at round 0 until the session starts, and its first round, a
	// play round, is round 1.
	if arena.CurrentRound == 0 && !arena.nothingToPlace() {
		arena.CurrentRound = 1
	}

	// The arena may come with a prebuilt unit queue,
	// so build the unit cache from it.
	uCache := map[ds.ID]*Unit{}
	if arena.UnitsQueue != nil {
		for _, u := range arena.UnitsQueue {
			if u == nil {
				continue
			}
			uCache[u.ID] = u
		}
	}
	// Corpses are on the board but not in the queue.
	if arena.Board != nil {
		for _, c := range arena.Board.Cells {
			if c != nil && c.Unit != nil {
				uCache[c.Unit.ID] = c.Unit
			}
		}
	}

	if arena.Stats == nil {
		arena.Stats = NewGameStats(time.Now())
	}
	if len(arena.Stats.Parties) == 0 {
		arena.snapshotParties() // a prepared arena, not one from NewArena
	}

	return &Session{
		Arena:     arena,
		P1Events:  make(chan api.OutMessage, 128),
		P2Events:  make(chan api.OutMessage, 128),
		Log:       NewGameLog(),
		unitCache: uCache,
		timers:    make(map[ds.ID]*time.Timer),

		IdleAfter: DefaultIdleAfter,
		idle:      make(map[ds.ID]bool),

		ReconnectGrace: DefaultReconnectGrace,
		away:           make(map[ds.ID]*time.Timer),
		catchingUp:     make(map[ds.ID]bool),
		rejoinTokens:   [2]string{newRejoinToken(), newRejoinToken()},
	}
}

// Start sends the initial game state to both players and begins the game loop
// if the arena is already in PlayPhase.
// Start sends the initial game state to both players.
func (s *Session) Start() {
	s.send(s.Arena.Players[0].ID, api.OutMessage{
		Action: api.NewGameAction,
		Data:   s.newGamePayload(0),
	})

	s.send(s.Arena.Players[1].ID, api.OutMessage{
		Action: api.NewGameAction,
		Data:   s.newGamePayload(1),
	})

	if s.Arena.DisableBot {
		s.Arena.MarkPlayerReady(s.Arena.Players[1].ID)
	}
}

// Handle processes an inbound action from the given player.
func (s *Session) Handle(playerID ds.ID, action api.Action, data json.RawMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return
	}

	// Any action shows the player is there, not only activity:
	// bots never send activity, they just act.
	s.noteActivity(playerID)

	if s.endlessHolds(action) {
		s.sendErr(playerID, ErrUpgradesPending.Error())
		return
	}
	if s.OnAction != nil && action != api.ActivityAction {
		s.OnAction(playerID, action, data)
	}

	switch action {
	case api.ActivityAction:
		// noted above
	case api.ReadyToPlay:
		s.handleReadyToPlay(playerID)
	case api.UnitPlacedAction:
		s.handlePlaceUnit(playerID, data)
	case api.UnitMovedAction:
		s.handleUnitMoved(playerID, data)
	case api.EndTurnAction:
		s.handleEndTurn(playerID, data)
	case api.UseAbilityAction:
		s.handleUseAbility(playerID, data)
	case api.UseItemAction:
		s.handleUseItem(playerID)
	case api.SurrenderAction:
		s.handleSurrender(playerID)
	case api.EndlessUpgradeAction:
		s.handleEndlessUpgrade(playerID, data)
	default:
		s.sendErr(playerID, "unknown action: "+string(action))
	}

	s.flushEndlessState()
	s.flushGameLog()
}

// Close ends the session for good: it stops the turn and idle timers and
// closes both event channels, so readers ranging over them finish. Actions
// and timers that arrive later do nothing. Safe to call more than once.
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return
	}
	s.closed = true

	for arenaID := range s.timers {
		s.cancelTimer(arenaID)
	}
	s.stopIdleWatch()
	s.stopAwayTimers()

	close(s.P1Events)
	close(s.P2Events)
}

// Snapshot returns the match as it stands for playerID, as they are told of it when they
// rejoin. ErrMatchOver when it has ended.
func (s *Session) Snapshot(playerID ds.ID) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	p, idx := s.Arena.PlayerByID(playerID)
	if s.closed || s.Arena.Phase == GameOverPhase || p == nil {
		return nil, ErrMatchOver
	}

	return json.Marshal(s.newGamePayload(idx))
}

// handleReadyToPlay marks the player ready and starts the game loop
// once both players have confirmed. A player who rejoined a running match
// is told where it stands instead.
func (s *Session) handleReadyToPlay(playerID ds.ID) {
	if s.started {
		s.sendLogHistory(playerID)
		s.resendTurn(playerID)
		return
	}

	s.send(playerID, api.OutMessage{Action: api.WaitingForOpponent})

	if !s.Arena.MarkPlayerReady(playerID) {
		return
	}
	s.started = true
	log.Printf("[session] both ready, advancing game loop")

	for _, p := range s.Arena.Players {
		s.Log.LogSystem(`%s connected`, playerTag(p))
	}
	s.Log.LogSystem("Game started.")
	if s.Arena.CurrentRound > 0 { // else the first round starts at once and logs itself
		s.Log.LogSystem(roundTag(s.Arena.CurrentRound))
	}

	s.joinBattle()
	s.advanceGameLoop()
}

// handlePlaceUnit places a unit from the player's hand onto the board.
func (s *Session) handlePlaceUnit(playerID ds.ID, data json.RawMessage) {
	var req UnitPlacedPayload
	err := json.Unmarshal(data, &req)
	if err != nil {
		s.sendErr(playerID, "invalid unit_placed payload")
		return
	}

	u, err := s.Arena.PlaceUnitFromHandToBoard(req.TemplateID, req.Coord, playerID)
	if err != nil {
		s.sendErr(playerID, err.Error())
		return
	}

	s.unitCache[u.ID] = u

	s.sendToOpponent(playerID, api.OutMessage{
		Action: api.UnitPlacedAction,
		Data:   PlaceUnitPayload{Coord: req.Coord, Unit: u},
	})

	s.Log.LogAction(LogAction{
		Kind:  LogActionPlace,
		Actor: u,
		Coord: &req.Coord,
	})

	s.advanceGameLoop()
}

// handleUnitMoved moves the acting unit to the given coordinate.
func (s *Session) handleUnitMoved(playerID ds.ID, data json.RawMessage) {
	var req UnitMovedPayload
	err := json.Unmarshal(data, &req)
	if err != nil {
		s.sendErr(playerID, "invalid unit_moved payload")
		return
	}

	u := s.Arena.unitByID(req.UnitID)
	if u == nil {
		err = ErrUnitNotFound
		s.sendErr(playerID, err.Error())
		return
	}

	states, err := s.Arena.MoveUnit(req.UnitID, req.Coord, playerID)
	if err != nil {
		// The client moves its unit before the server answers: put it back
		// where the server has it, with the move points it really has.
		s.send(playerID, api.OutMessage{
			Action: api.ApplyStateAction,
			Data: []ApplyState{{
				MoveTo:   new(u.PosVal()),
				SetMP:    new(u.CurrentMP),
				ToUnitID: u.ID,
			}},
		})
		s.sendErr(playerID, err.Error())
		return
	}

	s.sendToOpponent(playerID, api.OutMessage{
		Action: api.UnitMovedAction,
		Data:   UnitMovedPayload{UnitID: req.UnitID, Coord: req.Coord},
	})

	s.Log.LogAction(LogAction{
		Kind:  LogActionMove,
		Actor: u,
		Coord: &req.Coord,
	})

	s.broadcastStates(playerID, states)
	s.joinBattle()
	s.watchSight()
}

// handleEndTurn ends the current unit's turn and advances the game loop.
func (s *Session) handleEndTurn(playerID ds.ID, data json.RawMessage) {
	var req EndTurnPayload
	if len(data) > 0 && string(data) != "null" {
		err := json.Unmarshal(data, &req)
		if err != nil {
			s.sendErr(playerID, "invalid end_turn payload")
			return
		}
	}

	// A late end_turn for a unit whose turn is already over (e.g. it died).
	if !req.UnitID.IsNil() && req.UnitID != s.Arena.ActiveUnitID {
		log.Printf("[session] end_turn for %s ignored, active unit is %s", req.UnitID, s.Arena.ActiveUnitID)
		return
	}

	u := s.Arena.unitByID(s.Arena.ActiveUnitID)
	if u == nil {
		err := ErrNoActingUnit
		s.sendErr(playerID, err.Error())
		return
	}

	// A refused request leaves the turn as it is, its timer included.
	states, err := s.Arena.EndTurn(playerID)
	if err != nil {
		s.sendErr(playerID, err.Error())
		return
	}

	s.cancelTimer(s.Arena.ID)
	s.Log.LogAction(LogAction{
		Kind:  LogActionEndTurn,
		Actor: u,
	})

	s.broadcastStates(playerID, states)

	if s.checkAndHandleGameOver() || s.checkEscape() {
		return
	}

	s.advanceGameLoop()
}

// handleUseAbility executes an ability for the acting unit.
func (s *Session) handleUseAbility(playerID ds.ID, data json.RawMessage) {
	var req UseAbilityPayload
	err := json.Unmarshal(data, &req)
	if err != nil {
		s.sendErr(playerID, "invalid use_ability payload")
		return
	}

	actingID := s.Arena.ActiveUnitID

	states, err := s.Arena.UseAbility(req, playerID)
	if err != nil {
		s.sendErr(playerID, err.Error())
		return
	}

	// The caster may have died during its own ability (e.g. to a Cover Fire
	// counter-attack). Then its states still go out and the turn moves on.
	defer s.advanceIfActingUnitDied(actingID)

	// The cache also has dead units.
	u := s.unitCache[req.UnitID]
	if u == nil {
		log.Printf("[session] use_ability: unit %s not in cache", req.UnitID)
		s.broadcastStates(playerID, states)
		return
	}

	action := LogAction{
		Kind:      LogActionAbility,
		Actor:     u,
		AbilityID: req.AbilityID,
		Coord:     req.Target,
	}
	if req.Target != nil {
		// should ignore ShadowStep here, because unit moves to selected cell
		// so it becomes: Silver used ShadowStep on Silver
		if target := s.Arena.UnitAt(*req.Target); target != nil && !req.AbilityID.Is(ability.ShadowStep) {
			action.Target = target
		}
	}
	s.Log.LogAction(action)

	if s.checkAndHandleGameOver() {
		return
	}

	s.broadcastStates(playerID, states)
	s.joinBattle()
	s.watchSight()
}

// handleUseItem has the acting unit use the item it carries.
func (s *Session) handleUseItem(playerID ds.ID) {
	var it *Item
	actor := s.Arena.ActingUnit()
	if actor != nil {
		it = actor.Item
	}

	states, err := s.Arena.UseItem(playerID)
	if err != nil {
		s.sendErr(playerID, err.Error())
		return
	}

	s.Log.LogAction(LogAction{Kind: LogActionItem, Actor: actor, Item: it})
	s.broadcastStates(playerID, states)
}

// advanceIfActingUnitDied starts the next turn when the unit acting since
// actingID died mid-turn. Its turn is over, so nobody has to end it: the
// queue already points at the next unit (see Arena.RemoveUnitFromQueue).
func (s *Session) advanceIfActingUnitDied(actingID ds.ID) {
	if s.Arena.Phase == GameOverPhase || actingID.IsNil() {
		return
	}

	u := s.unitCache[actingID]
	if u == nil || u.Alive() {
		return
	}

	s.cancelTimer(s.Arena.ID)
	s.advanceGameLoop()
}

// handleSurrender ends the match with the surrendering player losing.
func (s *Session) handleSurrender(playerID ds.ID) {
	u := s.Arena.ActingUnit()
	if u != nil {
		s.Log.LogAction(LogAction{
			Kind:  LogActionSurrender,
			Actor: u,
		})
	}

	s.Arena.Phase = GameOverPhase
	s.cancelTimer(s.Arena.ID)

	s.Arena.FinalizeStats(time.Now())

	s.send(playerID, api.OutMessage{Action: api.YouLoseAction, Data: s.Arena.Stats})
	s.sendToOpponent(playerID, api.OutMessage{Action: api.OppSurrenderedAction, Data: s.Arena.Stats})

	_, loserIdx := s.Arena.PlayerByID(playerID)
	if s.OnGameOver != nil && loserIdx >= 0 {
		s.OnGameOver(Result{WinnerIndex: 1 - loserIdx, Reason: EndReasonSurrender})
	}
}

// advanceGameLoop steps through placement and play phases.
func (s *Session) advanceGameLoop() {
	switch s.Arena.Phase {
	case PlacementPhase:
		s.runPlacementPhase()
	case PlayPhase:
		s.advancePlayPhase()
	case GameOverPhase:
		return
	}
}

// advancePlayPhase activates the next unit or transitions to placement
// if no units remain in the queue.
func (s *Session) advancePlayPhase() {
	activeUnit := s.Arena.ActingUnit()
	if activeUnit == nil {
		if s.Arena.Players[0].HasUnitsInHand() || s.Arena.Players[1].HasUnitsInHand() {
			s.Arena.Phase = PlacementPhase
			s.runPlacementPhase()
		} else {
			s.startNewRound()
		}
		return
	}

	s.broadcast(api.OutMessage{
		Action: api.ActiveUnitChangedAction,
		Data:   ActiveUnitChangedPayload{UnitID: activeUnit.ID},
	})
	s.Log.LogAction(LogAction{
		Kind:  LogActionStartTurn,
		Actor: activeUnit,
	})

	owner, ownerIdx := s.Arena.PlayerByUnitID(activeUnit.ID)
	if owner == nil {
		log.Printf("[session] owner is nil, returning")
		return
	}

	s.Arena.ActivePlayer = ownerIdx

	states := OnTurnStart(s.Arena, activeUnit)

	// Poison can kill the unit before it acts. Its turn is over then, and the
	// queue already points at the next unit (see Arena.RemoveUnitFromQueue):
	// ending the turn here would end the next unit's turn.
	if !activeUnit.Alive() {
		s.broadcastStates(owner.ID, states)
		if s.checkAndHandleGameOver() {
			return
		}
		s.advanceGameLoop()
		return
	}

	if states.HasSkipTurn() {
		s.broadcastStates(owner.ID, states)
		endStates, err := s.Arena.EndTurn(owner.ID)
		if err != nil {
			log.Printf("[session] EndTurn error on skip: %v", err)
			return
		}
		s.broadcastStates(owner.ID, endStates)
		if s.checkEscape() {
			return
		}
		s.advanceGameLoop()
		return
	}

	s.send(owner.ID, api.OutMessage{
		Action: api.PlayUnitAction,
		Data:   PlayUnitPayload{UnitID: activeUnit.ID},
	})
	s.broadcastStates(owner.ID, states)
	s.sendToOpponent(owner.ID, api.OutMessage{Action: api.WaitingForOpponent})
	s.scheduleTimer(s.Arena, activeUnit.ID)
	s.waitFor(owner.ID)
}

// runPlacementPhase directs each player to place units in turn.
func (s *Session) runPlacementPhase() {
	p1Done := s.Arena.IsPlayerPlacementDone(0)
	p2Done := s.Arena.IsPlayerPlacementDone(1)

	if p1Done && p2Done {
		s.startNewRound()
		return
	}

	actorIdx := s.Arena.PlacementActorIndex()
	actor := s.Arena.Players[actorIdx]
	other := s.Arena.Players[1-actorIdx]

	s.send(actor.ID, api.OutMessage{Action: api.PlaceUnitAction})
	s.send(other.ID, api.OutMessage{Action: api.WaitingForOpponent})
	s.waitFor(actor.ID)
}

// startNewRound resets per-round state and begins the next round.
func (s *Session) startNewRound() {
	ar := s.Arena
	// The last round to hold out for is over: the game ends on that round.
	if ar.WinAfterRounds > 0 && ar.CurrentRound >= ar.WinAfterRounds {
		ar.heldOut = true
		if s.checkAndHandleGameOver() {
			return
		}
	}

	ar.CurrentRound++
	ar.Phase = PlayPhase

	s.Log.LogSystem(roundTag(s.Arena.CurrentRound))

	for _, u := range ar.UnitsQueue {
		u.CurrentAP = u.BaseAP
		u.CurrentMP = u.BaseMP
	}

	if len(ar.UnitsQueue) > 0 {
		ar.ActiveUnitID = ar.UnitsQueue[0].ID
	} else {
		ar.ActiveUnitID = ds.NilID
	}

	if ar.UnitsPerPlacementPhase > 1 {
		ar.UnitsPerPlacementPhase--
	}

	ar.Players[0].UnitsPlacedThisRound = 0
	ar.Players[1].UnitsPlacedThisRound = 0
	ar.Players[0].PhantomAPSpent = 0
	ar.Players[1].PhantomAPSpent = 0

	s.broadcast(api.OutMessage{Action: api.NewRound})
	s.broadcastStates(ar.Players[ar.ActivePlayer].ID, ar.ResetRoundCooldowns())
	s.broadcastStates(ar.Players[ar.ActivePlayer].ID, ar.DecayCorpses())
	s.spawnEndlessEnemies() // after the decay: a corpse gone with it lets its enemy back
	s.broadcastStates(ar.Players[ar.ActivePlayer].ID, ar.RecalculatePhantomAP())
	if s.holdForEndlessUpgrades() {
		return // the round goes on once the player has spent the points
	}
	s.advanceGameLoop()
}

// checkAndHandleGameOver checks for a winner and sends game-over events.
// A game already over stays over and is not announced again: the bot still
// ends the turn of the unit whose ability decided the game.
func (s *Session) checkAndHandleGameOver() bool {
	if s.Arena.DisableGameOver {
		return false
	}
	if s.Arena.Phase == GameOverPhase {
		return true
	}

	loserIdx := s.Arena.CheckGameOver()
	if loserIdx < 0 {
		return false
	}

	loser := s.Arena.Players[loserIdx]
	winner := s.Arena.Players[1-loserIdx]

	s.Arena.FinalizeStats(time.Now())

	s.Log.LogSystem(`%s wins`, playerTag(winner))

	s.send(loser.ID, api.OutMessage{Action: api.YouLoseAction, Data: s.Arena.Stats})
	s.send(winner.ID, api.OutMessage{Action: api.YouWinAction, Data: s.Arena.Stats})
	s.Arena.Phase = GameOverPhase
	s.cancelTimer(s.Arena.ID)
	if s.OnGameOver != nil {
		s.OnGameOver(Result{WinnerIndex: 1 - loserIdx, Reason: EndReasonNormal})
	}

	return true
}

// send enqueues an outbound event directed at a specific player.
func (s *Session) send(playerID ds.ID, msg api.OutMessage) {
	if s.closed {
		return
	}

	if playerID == s.Arena.Players[0].ID {
		s.P1Events <- msg
	} else {
		s.P2Events <- msg
	}
}

// sendToOpponent enqueues an outbound event directed at the opponent of playerID.
func (s *Session) sendToOpponent(playerID ds.ID, msg api.OutMessage) {
	for _, p := range s.Arena.Players {
		if p.ID != playerID {
			s.send(p.ID, msg)
			return
		}
	}
}

// broadcast enqueues an outbound event directed at all players in the session.
func (s *Session) broadcast(msg api.OutMessage) {
	for _, p := range s.Arena.Players {
		s.send(p.ID, msg)
	}
}

// broadcastStates routes ApplyStates to Self, Opponent, and Global channels,
// and logs any loggable effects from the states.
// What the units have learnt meanwhile goes with them.
func (s *Session) broadcastStates(playerID ds.ID, states ApplyStates) {
	states.With(s.Arena.TakeLessons())
	s.logStates(states) // log before sending so flush picks them up together

	if len(states.Global) > 0 {
		s.broadcast(api.OutMessage{Action: api.ApplyStateAction, Data: states.Global})
	}
	if len(states.Self) > 0 {
		s.send(playerID, api.OutMessage{Action: api.ApplyStateAction, Data: states.Self})
	}
	if len(states.Opponent) > 0 {
		s.sendToOpponent(playerID, api.OutMessage{Action: api.ApplyStateAction, Data: states.Opponent})
	}
}

// sendErr sends an error message to the given player.
func (s *Session) sendErr(playerID ds.ID, msg string) {
	s.Log.LogError(playerID, msg)
	s.send(playerID, api.OutMessage{
		Action: api.ErrorAction,
		Data:   map[string]string{"message": msg},
	})
}

// scheduleTimer sets a turn timer that force-ends the turn on expiry.
func (s *Session) scheduleTimer(ar *Arena, unitID ds.ID) {
	if ar.DisableTurnTimer {
		return
	}

	s.cancelTimer(ar.ID)
	t := time.AfterFunc(TurnTimeSeconds*time.Second, func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		if s.closed || ar.ActiveUnitID != unitID {
			return
		}
		owner := ar.Players[ar.ActivePlayer]
		states, err := ar.EndTurn(owner.ID)
		if err != nil {
			log.Printf("[session] EndTurn error on timeout: %v", err)
			return
		}
		s.broadcastStates(owner.ID, states)
		s.advanceGameLoop()
	})
	s.timers[ar.ID] = t
}

// cancelTimer stops and removes the active turn timer for the given arena.
func (s *Session) cancelTimer(arenaID ds.ID) {
	if t, ok := s.timers[arenaID]; ok {
		t.Stop()
		delete(s.timers, arenaID)
	}
}

// flushGameLog drains all pending log messages and delivers each to the
// appropriate player(s). Call at the end of every Handle case.
func (s *Session) flushGameLog() {
	for {
		select {
		case msg := <-s.Log.Out:
			out := api.OutMessage{Action: api.GameLogAction, Data: msg}
			for _, p := range s.Arena.Players {
				if seesLogMessage(msg, p.ID) && !s.catchingUp[p.ID] {
					s.send(p.ID, out)
				}
			}
		default:
			return
		}
	}
}

func (s *Session) logStates(states ApplyStates) {
	all := append(append(states.Global, states.Self...), states.Opponent...)
	for _, st := range all {
		s.logState(st)
	}
}

func (s *Session) logState(st ApplyState) {
	if st.ToUnitID.IsNil() {
		return
	}
	unit := unitTag(s.unitCache[st.ToUnitID])

	if st.ChangeHP != nil {
		if *st.ChangeHP < 0 {
			s.Log.LogEffect(fmt.Sprintf("%s took <damage>%d</damage> damage", unit, -*st.ChangeHP))
		} else {
			s.Log.LogEffect(fmt.Sprintf("%s healed <hp>+%d</hp>", unit, *st.ChangeHP))
		}
	}
	if st.ChangeShield != nil {
		if *st.ChangeShield > 0 {
			s.Log.LogEffect(fmt.Sprintf("%s gained <shield>+%d</shield> shield", unit, *st.ChangeShield))
		} else if *st.ChangeShield < 0 {
			s.Log.LogEffect(fmt.Sprintf("%s lost <damage>%d</damage> shield", unit, -*st.ChangeShield))
		}
	}
	if st.AddStatus != nil {
		name := status.ByType(*st.AddStatus).Name
		s.Log.LogEffect(fmt.Sprintf("%s received status <ability>%s</ability>", unit, name))
	}
	if st.RemoveStatus != nil {
		name := status.ByType(*st.RemoveStatus).Name
		s.Log.LogEffect(fmt.Sprintf("%s lost status <ability>%s</ability>", unit, name))
	}
	if st.ChangeAP != nil {
		s.Log.LogEffect(fmt.Sprintf("%s received <ap>%d</ap> AP", unit, *st.ChangeAP))
	}
	if st.MoveTo != nil && st.MoveCause != "" {
		s.Log.LogEffect(fmt.Sprintf("%s %s %s", unit, st.MoveCause, *st.MoveTo))
	}
	if st.IsDead {
		s.Log.LogEffect(unit + " died")
	}
	if st.Raised {
		s.Log.LogEffect(unit + " rose from the dead")
	}
	if st.RemoveCorpse {
		s.Log.LogEffect(goneText(unit))
	}
	if st.UseAbility != nil {
		ab := ability.ByID(st.UseAbility.AbilityID)
		unitID := st.UseAbility.UnitID
		unit := unitTag(s.unitCache[unitID])

		if ab.IsPassive { // active abilities will be logged by Handler
			name := fmt.Sprintf("<ability>%s</ability>", ab.Name)
			if st.UseAbility.Target != nil {
				target := s.Arena.UnitAt(*st.UseAbility.Target)
				if target != nil {
					targetTag := unitTag(target)
					s.Log.LogEffect(fmt.Sprintf("%s triggered %s on %s", unit, name, targetTag))
				} else {
					s.Log.LogEffect(fmt.Sprintf("%s triggered %s at %s", unit, name, st.UseAbility.Target))
				}
			} else {
				s.Log.LogEffect(fmt.Sprintf("%s triggered %s", unit, name))
			}
		}
	}
}

// newGamePayload builds the game state payload for the given player slot:
// the start of the match, or where it stands when the player rejoins.
func (s *Session) newGamePayload(myIndex int) NewGamePayload {
	arena := s.Arena
	cells := make(BoardCells, len(arena.Board.Cells))
	for coord, cell := range arena.Board.Cells {
		if cell == nil {
			continue
		}
		c := *cell
		if cell.IsSafeZone && cell.SafeZonePlayer != myIndex {
			c.IsSafeZone = false
		}
		cells[coord] = &c
	}

	turnTime := TurnTimeSeconds
	if arena.DisableTurnTimer {
		turnTime = 0
	}

	var activeUnitID ds.ID
	if arena.Phase == PlayPhase {
		activeUnitID = arena.ActiveUnitID
	}

	var endless *EndlessState
	if myIndex == 0 {
		endless = arena.EndlessState()
	}

	return NewGamePayload{
		Endless:                    endless,
		TurnTimeSeconds:            turnTime,
		MaxPhantomAPPerUnitPerTurn: MaxPhantomAPPerUnitPerTurn,
		ArenaID:                    arena.ID,
		Phase:                      arena.Phase,
		Board:                      &Board{Cells: cells, Walls: arena.Board.Walls},
		Queue:                      arena.UnitsQueue,
		Player:                     arena.Players[myIndex],
		Opponent:                   arena.Players[1-myIndex].Name,
		OpponentIsBot:              arena.Players[1-myIndex].IsBot,
		Round:                      arena.CurrentRound,
		ActiveUnitID:               activeUnitID,
		RejoinToken:                s.rejoinTokens[myIndex],
	}
}
