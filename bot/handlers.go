package bot

import (
	"encoding/json"
	"log"
	"time"

	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/api"
)

func (b *Bot) handleNewGame(data json.RawMessage) {
	var ng game.NewGamePayload
	err := json.Unmarshal(data, &ng)
	if err != nil {
		log.Printf("[bot] [new_game] unmarshal error: %s", err)
	}

	log.Printf("[bot] starting new game with %s", ng.Opponent)

	b.look(&ng)
	b.reply(api.ReadyToPlay, nil)
}

// look has the bot take in the match as ng tells of it.
func (b *Bot) look(ng *game.NewGamePayload) {
	b.state = &gameState{
		board:  ng.Board,
		player: ng.Player,
	}

	// A game started from a snapshot (e.g. a scenario) already has units on the board.
	for _, u := range ng.Queue {
		if u == nil {
			continue
		}
		b.addUnitToQueue(u)

		// The board and the queue are decoded separately: make the cell point
		// to the queue's unit so both see the same updates.
		if u.Pos != nil && ng.Board != nil {
			if cell := ng.Board.Cells[*u.Pos]; cell != nil && cell.Unit != nil && cell.Unit.ID == u.ID {
				cell.Unit = u
			}
		}
	}
}

func (b *Bot) handleOpponentUnitPlaced(data json.RawMessage) {
	var load game.PlaceUnitPayload
	err := json.Unmarshal(data, &load)
	if err != nil {
		log.Printf("[bot] [unit_placed] unmarshal error: %s", err)
		return
	}

	load.Unit.Pos = &load.Coord

	cell := b.state.board.Cells[load.Coord]
	if cell == nil { // a foe of the adventure joins from off the board
		cell = &game.BoardCell{Coord: load.Coord}
		b.state.board.Cells[load.Coord] = cell
	}
	cell.Unit = load.Unit

	b.addUnitToQueue(load.Unit)
}

func (b *Bot) handlePlaceUnit() {
	time.Sleep(b.Delay)

	unit := b.pickRandomUnitFromHand()
	if unit == nil {
		log.Println("[bot] handlePlaceUnit: no units in hand")
		return
	}

	pos, err := b.randomUnoccupiedSafeZonePos()
	if err != nil {
		log.Printf("[bot] [handlePlaceUnit]: %s", err)
		return
	}

	b.placeUnitAt(unit, pos)
	b.addUnitToQueue(unit)
	b.reply(api.UnitPlacedAction, game.UnitPlacedPayload{
		Coord:      pos,
		TemplateID: unit.TemplateID,
	})
}

func (b *Bot) handlePlayUnit(data json.RawMessage) {
	var load game.PlayUnitPayload
	err := json.Unmarshal(data, &load)
	if err != nil {
		log.Printf("[bot] [play_unit] unmarshal error: %s", err)
		return
	}
	b.playingUnitID = load.UnitID
	time.Sleep(b.Delay)

	u := b.unitByID(load.UnitID)
	if u == nil {
		log.Printf("[bot] [play_unit] unit %s not found", load.UnitID)
		b.endTurn()
		return
	}

	act := b.simulateUnitTurn(u)
	if act == nil {
		b.endTurn()
		return
	}

	if act.moveUnit != nil {
		b.placeUnitAt(u, *act.moveUnit)
		b.reply(api.UnitMovedAction, game.UnitMovedPayload{
			UnitID: u.ID,
			Coord:  *act.moveUnit,
		})
		time.Sleep(b.Delay)
	}

	if act.useAbility != nil {
		b.reply(api.UseAbilityAction, game.UseAbilityPayload{
			UnitID:    u.ID,
			AbilityID: act.useAbility.abilityID,
			Target:    act.useAbility.target,
		})
		if act.useAbility.abilityID.Is(ability.ShadowStep) {
			// Only the opponent is told where the unit is now.
			b.placeUnitAt(u, *act.useAbility.target)
		}
		time.Sleep(b.Delay)
	}

	b.endTurn()
}

func (b *Bot) handleOpponentUnitMoved(data json.RawMessage) {
	var load game.UnitMovedPayload
	err := json.Unmarshal(data, &load)
	if err != nil {
		log.Printf("[bot] [unit_moved] unmarshal error: %s", err)
		return
	}

	u := b.unitByID(load.UnitID)
	if u == nil {
		log.Printf("[bot] [unit_moved] unit %s not found", load.UnitID)
		return
	}

	b.placeUnitAt(u, load.Coord)
}

func (b *Bot) handleApplyState(data json.RawMessage) {
	var load []game.ApplyState
	err := json.Unmarshal(data, &load)
	if err != nil {
		log.Printf("[bot] [apply_state] unmarshal error: %s", err)
		return
	}

	for _, st := range load {
		if st.MoveTo != nil {
			b.moveUnit(st.ToUnitID, *st.MoveTo)
		}
		if st.IsDead {
			b.killUnit(st.ToUnitID)
		}
		if st.RemoveCorpse {
			b.removeCorpse(st.ToUnitID)
		}
		if st.Raised {
			b.raiseUnit(st.ToUnitID)
		}
		if st.SetPhantomAP != nil {
			b.state.player.PhantomAP = *st.SetPhantomAP
		}

		if st.ToUnitID.IsZero() || st.RemoveCorpse {
			continue
		}

		u := b.unitByID(st.ToUnitID)
		if u == nil {
			u = b.corpseByID(st.ToUnitID) // e.g. corpse HP decay
		}
		if u == nil {
			log.Printf("[bot] [apply_state] unit %s not found", st.ToUnitID)
			continue
		}

		if st.SetHP != nil {
			u.CurrentHP = *st.SetHP
		}
		if st.SetBaseHP != nil {
			u.BaseHP = *st.SetBaseHP
		}
		if st.SetAP != nil {
			u.CurrentAP = *st.SetAP
		}
		if st.SetMP != nil {
			u.CurrentMP = *st.SetMP
		}
		if st.SetBaseMP != nil {
			u.BaseMP = *st.SetBaseMP
		}
		if st.SetShield != nil {
			u.CurrentShield = *st.SetShield
		}
		if st.SetAtk != nil {
			u.CurrentAtk = *st.SetAtk
		}
		if st.SetCooldown != nil {
			for abID, cd := range *st.SetCooldown {
				u.SetCooldown(abID, cd)
			}
		}
		if st.AddStatus != nil {
			b.addUnitStatus(u, *st.AddStatus, st.AddStatusMeta)
		}
		if st.RemoveStatus != nil {
			b.removeUnitStatus(u, *st.RemoveStatus)
		}

		if st.SetStatusDuration != nil {
			b.updateUnitStatusDuration(u, st.SetStatusDuration)
		}
	}
}

func (b *Bot) handleNewRound() {
	for _, u := range b.state.queue {
		u.CurrentAP = u.BaseAP
		u.CurrentMP = u.BaseMP
	}
}

func (b *Bot) handleGameOver(action api.Action) {
	switch action {
	case api.YouWinAction:
		log.Println("[bot] won!")
	case api.YouLoseAction:
		log.Println("[bot] lost")
	case api.OppSurrenderedAction:
		log.Println("[bot] opponent surrendered")
	case api.EscapedAction:
		log.Println("[bot] opponent got away")
	}

	b.t.close()
}

func (b *Bot) handleServerError(data json.RawMessage) {
	log.Printf("[bot] server error: %s", data)
}

func (b *Bot) handleOppDisconnected() {
	log.Println("[bot] gg bye!")
	b.t.close()
}
