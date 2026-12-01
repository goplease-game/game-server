package ws_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/goplease-game/game-server/api"
	"github.com/goplease-game/game-server/auth"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/report"
	"github.com/goplease-game/game-server/ws"
	"github.com/gorilla/websocket"
)

type connected struct {
	PlayerID  ds.ID  `json:"player_id"`
	UserID    ds.ID  `json:"user_id"`
	Username  string `json:"username"`
	AuthError string `json:"auth_error"`
}

func startServer(t *testing.T, verifier *auth.Verifier) string {
	t.Helper()

	hub := ws.NewHub(verifier)
	gs := ws.NewGameServer(hub, report.NewReporter("", ""))
	go hub.Run()
	go gs.Run()

	srv := httptest.NewServer(http.HandlerFunc(hub.ServeWS))
	t.Cleanup(srv.Close)

	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/play/"
}

func connect(t *testing.T, wsURL, ticket string) connected {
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

	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		var msg struct {
			Action api.Action      `json:"action"`
			Data   json.RawMessage `json:"data"`
		}
		if err := conn.ReadJSON(&msg); err != nil {
			t.Fatalf("read: %v", err)
		}
		if msg.Action != api.ConnectedAction {
			continue
		}

		var c connected
		if err := json.Unmarshal(msg.Data, &c); err != nil {
			t.Fatalf("unmarshal connected: %v", err)
		}
		return c
	}
}

func signTicket(t *testing.T, key ed25519.PrivateKey, userID ds.ID, username string) string {
	t.Helper()

	now := time.Now()
	s, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, struct {
		jwt.RegisteredClaims

		Username string `json:"username"`
	}{
		Username: username,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    auth.Issuer,
			Audience:  jwt.ClaimStrings{auth.Audience},
			Subject:   userID.String(),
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

func TestConnect(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	wsURL := startServer(t, auth.NewVerifier(pub))

	t.Run("guest without a ticket", func(t *testing.T) {
		c := connect(t, wsURL, "")
		if c.PlayerID.IsNil() || !c.UserID.IsNil() || c.Username != "" || c.AuthError != "" {
			t.Errorf("connected = %+v", c)
		}
	})

	t.Run("signed-in user with a valid ticket", func(t *testing.T) {
		userID := ds.NewID()
		c := connect(t, wsURL, signTicket(t, priv, userID, "alice"))
		if c.UserID != userID || c.Username != "alice" || c.AuthError != "" {
			t.Errorf("connected = %+v", c)
		}
		if c.PlayerID == userID {
			t.Error("player ID must be per connection, not the user ID")
		}
	})

	t.Run("guest with a rejected ticket", func(t *testing.T) {
		_, otherPriv, _ := ed25519.GenerateKey(rand.Reader)
		c := connect(t, wsURL, signTicket(t, otherPriv, ds.NewID(), "mallory"))
		if !c.UserID.IsNil() || c.Username != "" || c.AuthError == "" {
			t.Errorf("connected = %+v", c)
		}
	})

	t.Run("a ticket works only once", func(t *testing.T) {
		ticket := signTicket(t, priv, ds.NewID(), "bob")
		if c := connect(t, wsURL, ticket); c.Username != "bob" {
			t.Fatalf("first use: %+v", c)
		}
		if c := connect(t, wsURL, ticket); c.Username != "" || c.AuthError == "" {
			t.Errorf("second use: %+v", c)
		}
	})

	t.Run("client cannot pick its player ID", func(t *testing.T) {
		forged := ds.NewID()
		c := connect(t, wsURL+"?player_id="+forged.String(), "")
		if c.PlayerID == forged {
			t.Error("server accepted a player ID chosen by the client")
		}
	})
}

func TestConnectWithoutVerifier(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	wsURL := startServer(t, nil)

	c := connect(t, wsURL, signTicket(t, priv, ds.NewID(), "alice"))
	if !c.UserID.IsNil() || c.AuthError == "" {
		t.Errorf("connected = %+v", c)
	}
}
