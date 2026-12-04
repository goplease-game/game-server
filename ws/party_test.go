package ws_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/goplease-game/game-server/api"
	"github.com/goplease-game/game-server/auth"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/party"
	"github.com/gorilla/websocket"
)

func signPartyTicket(t *testing.T, key ed25519.PrivateKey, username string, p *party.Party) string {
	t.Helper()

	now := time.Now()
	s, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, struct {
		jwt.RegisteredClaims

		Username string       `json:"username"`
		Party    *party.Party `json:"party,omitempty"`
	}{
		Username: username,
		Party:    p,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    auth.Issuer,
			Audience:  jwt.ClaimStrings{auth.Audience},
			Subject:   ds.NewID().String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
			ID:        ds.NewID().String(),
		},
	}).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}

	return s
}

type handUnit struct {
	TemplateID int    `json:"template_id"`
	Name       string `json:"name"`
	Portrait   string `json:"portrait"`
	BaseHP     int    `json:"base_hp"`
}

// startGame connects with the ticket, asks for a game and returns the
// units the player gets in hand.
func startGame(t *testing.T, wsURL, ticket string) <-chan []handUnit {
	t.Helper()

	if ticket != "" {
		wsURL += "?ticket=" + url.QueryEscape(ticket)
	}

	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	err = conn.WriteJSON(api.InMessage{Action: api.NewGameAction})
	if err != nil {
		t.Fatalf("write: %v", err)
	}

	units := make(chan []handUnit, 1)
	go func() {
		defer close(units)

		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		for {
			var msg struct {
				Action api.Action      `json:"action"`
				Data   json.RawMessage `json:"data"`
			}
			if conn.ReadJSON(&msg) != nil {
				return
			}
			if msg.Action != api.NewGameAction {
				continue
			}

			var game struct {
				Player struct {
					Units []handUnit `json:"units"`
				} `json:"player"`
			}
			if json.Unmarshal(msg.Data, &game) == nil {
				units <- game.Player.Units
			}
			return
		}
	}()

	return units
}

func TestPlayersGetTheirParties(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	wsURL := startServer(t, auth.NewVerifier(pub))

	own := party.Default()
	own.Units[0].Name = "Basil"
	own.Units[0].Portrait = "july"

	alice := startGame(t, wsURL, signPartyTicket(t, priv, "alice", &own))
	guest := startGame(t, wsURL, "")

	for name, ch := range map[string]<-chan []handUnit{"alice": alice, "guest": guest} {
		units := <-ch
		if len(units) != party.Size {
			t.Fatalf("%s got %d units, want %d", name, len(units), party.Size)
		}

		want := party.Default().Units[0]
		if name == "alice" {
			want = own.Units[0]
		}
		got := units[0]
		if got.TemplateID != 1 || got.Name != want.Name || got.Portrait != want.Portrait || got.BaseHP != want.HP {
			t.Errorf("%s's first unit = %+v, want %s (%s, %d HP)", name, got, want.Name, want.Portrait, want.HP)
		}
	}
}
