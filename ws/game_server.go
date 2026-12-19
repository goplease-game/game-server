// Package ws ...
package ws

import (
	"encoding/json"
	"errors"
	"log"
	"sync"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/api"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/match"
	"github.com/goplease-game/game-server/report"
)

// GameServer wires the WebSocket communication layer with the core game domain.
type GameServer struct {
	hub           *Hub
	matchmaker    *match.Matchmaker
	log           *ActionLogger
	reporter      *report.Reporter
	sessions      sync.Map // ds.ID → *game.Session
	playerSession sync.Map // ds.ID → *game.Session
	// seats maps a rejoin token to the player it lets back into a match.
	seats sync.Map // string → seat
}

// NewGameServer instantiates and returns a fully initialized GameServer.
// Finished matches are sent to reporter.
func NewGameServer(hub *Hub, reporter *report.Reporter) *GameServer {
	gs := &GameServer{
		hub:      hub,
		log:      NewActionLogger(true),
		reporter: reporter,
	}
	gs.matchmaker = match.New(gs.notifyMatchFound, gs.profileOf)
	return gs
}

// Run boots up the central server message polling thread.
func (gs *GameServer) Run() {
	for event := range gs.hub.Events {
		switch event.Kind {
		case EventConnected:
			gs.onConnect(event.Client)
		case EventDisconnected:
			gs.onDisconnect(event.Client)
		case EventMessage:
			gs.onMessage(event.Client, event.Msg)
		}
	}
}

// profileOf returns the signed-in user behind a connected player.
func (gs *GameServer) profileOf(playerID ds.ID) (match.Profile, bool) {
	c := gs.hub.ClientByPlayerID(playerID)
	if c == nil || c.Identity == nil {
		return match.Profile{}, false
	}

	return match.Profile{
		UserID:   c.Identity.UserID,
		Username: c.Identity.Username,
		Party:    c.Identity.Party,
	}, true
}

// onConnect sends the connected message to a newly joined client.
func (gs *GameServer) onConnect(c *Client) {
	resp := ConnectedResponse{PlayerID: c.PlayerID}
	if c.Identity != nil {
		resp.UserID = c.Identity.UserID
		resp.Username = c.Identity.Username
	}
	if c.AuthError != nil {
		resp.AuthError = c.AuthError.Error()
	}

	c.Send(api.OutMessage{
		Action: api.ConnectedAction,
		Data:   resp,
	})
}

// onDisconnect removes the client from matchmaking and, when it was in a
// match, tells the session, which waits for the player to rejoin.
func (gs *GameServer) onDisconnect(c *Client) {
	// The player rejoined on another connection: this one is just the old one.
	if current := gs.hub.ClientByPlayerID(c.PlayerID); current != nil && current != c {
		return
	}

	gs.matchmaker.Cancel(c.PlayerID)

	if session := gs.sessionByPlayerID(c.PlayerID); session != nil {
		session.HandleDisconnect(c.PlayerID, c.Quit)
	}
}

// onMessage dispatches an inbound client message to the appropriate handler.
func (gs *GameServer) onMessage(c *Client, msg api.InMessage) {
	gs.log.Received(c.PlayerID.String()[:8], string(msg.Action))

	switch msg.Action {
	case api.NewGameAction:
		gs.prepareNewGame(c)

	case api.NewEndlessGameAction:
		gs.prepareEndlessGame(c)

	case api.CancelMatchAction:
		gs.matchmaker.Cancel(c.PlayerID)
		c.Send(api.OutMessage{Action: api.MatchCancelledAction})

	case api.CreateFriendGameAction:
		gs.createFriendGame(c)

	case api.JoinFriendGameAction:
		gs.joinFriendGame(c, msg.Data)

	case api.CancelFriendRoomAction:
		gs.matchmaker.CancelFriendRoom(c.PlayerID)

	case api.RejoinMatchAction:
		gs.rejoinMatch(c, msg.Data)

	default:
		session := gs.sessionByPlayerID(c.PlayerID)
		if session == nil {
			c.Send(errMsg("session not found"))
			return
		}
		session.Handle(c.PlayerID, msg.Action, msg.Data)
	}
}

// prepareNewGame enqueues the client in matchmaking.
func (gs *GameServer) prepareNewGame(c *Client) {
	gs.matchmaker.Enqueue(c.PlayerID, false, gs.notifyMatchFound)
	c.Send(api.OutMessage{Action: api.SearchingOppAction})
}

// prepareEndlessGame starts an endless run for the client against a bot.
// The bot connects like any player, so the run starts in the background.
func (gs *GameServer) prepareEndlessGame(c *Client) {
	c.Send(api.OutMessage{Action: api.SearchingOppAction})

	go func() {
		if err := gs.matchmaker.StartEndless(c.PlayerID, gs.notifyMatchFound); err != nil {
			log.Printf("[ws] endless run for %s: %v", c.PlayerID, err)
			c.Send(errMsg("could not start the endless run"))
		}
	}()
}

// notifyMatchFound is the matchmaker callback — creates a Session and wires both players.
func (gs *GameServer) notifyMatchFound(arena *game.Arena, playerIndex int) {
	p := arena.Players[playerIndex]
	client := gs.hub.ClientByPlayerID(p.ID)
	if client == nil {
		return
	}
	gs.startSession(arena, client)
}

// startSession creates a Session for the arena and wires the WebSocket client to it.
func (gs *GameServer) startSession(arena *game.Arena, c *Client) {
	_, loaded := gs.sessions.LoadOrStore(arena.ID, (*game.Session)(nil))
	if !loaded {
		p1 := arena.Players[0]
		p2 := arena.Players[1]
		session := game.NewSessionFromSnapshot(arena)
		session.OnGameOver = func(res game.Result) {
			gs.reporter.Report(report.NewMatchReport(arena, res))

			gs.sessions.Delete(arena.ID)
			gs.playerSession.Delete(p1.ID)
			gs.playerSession.Delete(p2.ID)
			gs.seats.Delete(session.RejoinToken(0))
			gs.seats.Delete(session.RejoinToken(1))
			gs.matchmaker.CloseArena(arena.ID)
		}
		gs.sessions.Store(arena.ID, session)
		gs.playerSession.Store(p1.ID, session)
		gs.playerSession.Store(p2.ID, session)
		gs.seats.Store(session.RejoinToken(0), seat{session: session, playerID: p1.ID})
		gs.seats.Store(session.RejoinToken(1), seat{session: session, playerID: p2.ID})

		go gs.pumpEvents(session.P1Events, p1.ID)
		go gs.pumpEvents(session.P2Events, p2.ID)

		session.Start()
	}

	c.ArenaID = arena.ID
}

// pumpEvents forwards Session events to the corresponding WebSocket client.
func (gs *GameServer) pumpEvents(events <-chan api.OutMessage, playerID ds.ID) {
	for msg := range events {
		c := gs.hub.ClientByPlayerID(playerID)
		if c != nil {
			c.Send(msg)
		}
	}
}

// sessionByPlayerID returns the active Session for the given player.
func (gs *GameServer) sessionByPlayerID(playerID ds.ID) *game.Session {
	v, ok := gs.playerSession.Load(playerID)
	if !ok {
		return nil
	}

	return v.(*game.Session)
}

// createFriendGame creates a friend room and returns the join code to the client.
func (gs *GameServer) createFriendGame(c *Client) {
	code := gs.matchmaker.CreateFriendRoom(c.PlayerID, gs.notifyMatchFound)
	c.Send(api.OutMessage{
		Action: api.FriendRoomCreatedAction,
		Data:   FriendRoomCreatedResponse{JoinCode: code},
	})
}

// joinFriendGame finds the room by code and starts the game for both players.
func (gs *GameServer) joinFriendGame(c *Client, data json.RawMessage) {
	var req JoinFriendGameRequest
	err := json.Unmarshal(data, &req)
	if err != nil {
		c.Send(errMsg("invalid request"))
		return
	}

	err = gs.matchmaker.JoinFriendRoom(req.JoinCode, c.PlayerID, gs.notifyMatchFound)
	switch {
	case errors.Is(err, match.ErrFriendRoomNotFound):
		c.Send(api.OutMessage{Action: api.FriendRoomNotFound})
	case errors.Is(err, match.ErrFriendRoomExpired):
		c.Send(api.OutMessage{Action: api.FriendRoomExpiredAction})
	case err != nil:
		c.Send(errMsg(err.Error()))
	}
}

// seat is a player's place in a match, for rejoining it.
type seat struct {
	session  *game.Session
	playerID ds.ID
}

// rejoinMatch puts the client back into the match its rejoin token is for,
// as the same player, or ends that match with the player losing when they
// abandon it. An unknown token (the match is over) gets rejoin_failed.
func (gs *GameServer) rejoinMatch(c *Client, data json.RawMessage) {
	var req game.RejoinMatchPayload
	err := json.Unmarshal(data, &req)
	if err != nil || req.Token == "" {
		c.Send(errMsg("invalid request"))
		return
	}

	v, ok := gs.seats.Load(req.Token)
	if !ok {
		c.Send(api.OutMessage{Action: api.RejoinFailedAction})
		return
	}
	st := v.(seat)

	gs.matchmaker.Cancel(c.PlayerID)
	gs.hub.Rebind(c, st.playerID)
	c.ArenaID = st.session.Arena.ID

	if req.Abandon {
		st.session.Abandon(st.playerID)
		return
	}

	err = st.session.Rejoin(st.playerID)
	if err != nil {
		c.Send(api.OutMessage{Action: api.RejoinFailedAction})
	}
}

// errMsg builds a standard error OutMessage.
func errMsg(msg string) api.OutMessage {
	return api.OutMessage{Action: api.ErrorAction, Data: map[string]string{"message": msg}}
}

// ConnectedResponse is sent to a client after successfully joining the server.
type ConnectedResponse struct {
	PlayerID ds.ID `json:"player_id"`

	// UserID and Username are set when the client presented a valid game
	// ticket; otherwise the client plays as a guest.
	UserID   ds.ID  `json:"user_id,omitzero"`
	Username string `json:"username,omitempty"`

	// AuthError explains why a presented ticket was rejected.
	AuthError string `json:"auth_error,omitempty"`
}

// ErrorResponse holds a standardized error payload.
type ErrorResponse struct {
	Message string `json:"message"`
}

// FriendRoomCreatedResponse is sent after successfully creating a friend room.
type FriendRoomCreatedResponse struct {
	JoinCode string `json:"join_code"`
}

// JoinFriendGameRequest is sent by the client to join a friend room.
type JoinFriendGameRequest struct {
	JoinCode string `json:"join_code"`
}
