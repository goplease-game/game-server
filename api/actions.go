package api

// Action identifies the type of message exchanged between client and server.
type Action string

// Action identifiers exchanged between client and server.
const (
	ConnectedAction         Action = "connected"
	NewGameAction           Action = "new_game"
	NewEndlessGameAction    Action = "new_endless_game"
	ReadyToPlay             Action = "ready_to_play"
	WaitingForOpponent      Action = "waiting_for_opponent"
	SearchingOppAction      Action = "searching_opp"
	PlaceUnitAction         Action = "place_unit"
	UnitPlacedAction        Action = "unit_placed"
	UnitMovedAction         Action = "unit_moved"
	EndTurnAction           Action = "end_turn"
	PlayUnitAction          Action = "play_unit"
	ApplyStateAction        Action = "apply_state"
	NewRound                Action = "new_round"
	YouWinAction            Action = "you_win"
	YouLoseAction           Action = "you_lose"
	SurrenderAction         Action = "surrender"
	OppSurrenderedAction    Action = "opponent_surrendered"
	// EscapedAction ends a battle of the adventure the party got away from.
	EscapedAction           Action = "escaped"
	OppDisconnectedAction   Action = "opp_disconnected"
	ActivityAction          Action = "activity"
	RejoinMatchAction       Action = "rejoin_match"
	RejoinFailedAction      Action = "rejoin_failed"
	CancelMatchAction       Action = "cancel_match"
	MatchCancelledAction    Action = "match_canceled"
	UseAbilityAction        Action = "use_ability"
	// UseItemAction has the acting unit use the item it carries.
	UseItemAction           Action = "use_item"
	ErrorAction             Action = "error"
	ActiveUnitChangedAction Action = "active_unit_changed"

	CreateFriendGameAction  Action = "create_friend_game"
	JoinFriendGameAction    Action = "join_friend_game"
	FriendRoomCreatedAction Action = "friend_room_created"
	FriendRoomNotFound      Action = "friend_room_not_found"
	FriendRoomExpiredAction Action = "friend_room_expired"
	CancelFriendRoomAction  Action = "cancel_friend_room"

	GameLogAction Action = "game_log"

	// EndlessStateAction tells the player of an endless run where it stands;
	// EndlessUpgradeAction spends one of their upgrade points.
	EndlessStateAction   Action = "endless_state"
	EndlessUpgradeAction Action = "endless_upgrade"
)
