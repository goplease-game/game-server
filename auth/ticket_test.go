package auth_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/goplease-game/game-server/auth"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/party"
)

type ticketClaims struct {
	jwt.RegisteredClaims

	Username string       `json:"username"`
	Party    *party.Party `json:"party,omitempty"`
}

func newKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	return pub, priv
}

func validClaims(userID ds.ID) ticketClaims {
	now := time.Now()
	return ticketClaims{
		Username: "alice",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    auth.Issuer,
			Audience:  jwt.ClaimStrings{auth.Audience},
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
			ID:        ds.NewID().String(),
		},
	}
}

func sign(t *testing.T, key ed25519.PrivateKey, c ticketClaims) string {
	t.Helper()

	s, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, c).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}

	return s
}

func TestVerifyValidTicket(t *testing.T) {
	pub, priv := newKey(t)
	v := auth.NewVerifier(pub)
	userID := ds.NewID()

	id, err := v.Verify(sign(t, priv, validClaims(userID)))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if id.UserID != userID || id.Username != "alice" {
		t.Errorf("identity = %+v", id)
	}
	if id.Party != nil {
		t.Errorf("party = %+v, want nil for a ticket without one", id.Party)
	}
}

func TestVerifyCarriesParty(t *testing.T) {
	pub, priv := newKey(t)
	v := auth.NewVerifier(pub)

	p := party.Default()
	p.Units[0].Name = "Basil"

	c := validClaims(ds.NewID())
	c.Party = &p

	id, err := v.Verify(sign(t, priv, c))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if id.Party == nil || id.Party.Units[0].Name != "Basil" || len(id.Party.Units) != party.Size {
		t.Errorf("party = %+v", id.Party)
	}
}

func TestVerifyRejectsReuse(t *testing.T) {
	pub, priv := newKey(t)
	v := auth.NewVerifier(pub)
	ticket := sign(t, priv, validClaims(ds.NewID()))

	if _, err := v.Verify(ticket); err != nil {
		t.Fatalf("first use: %v", err)
	}
	if _, err := v.Verify(ticket); !errors.Is(err, auth.ErrTicketReused) {
		t.Fatalf("second use: err = %v, want ErrTicketReused", err)
	}
}

func TestVerifyRejectsBadTickets(t *testing.T) {
	pub, priv := newKey(t)
	_, otherPriv := newKey(t)

	tests := []struct {
		name   string
		ticket func() string
	}{
		{"signed with another key", func() string {
			return sign(t, otherPriv, validClaims(ds.NewID()))
		}},
		{"expired", func() string {
			c := validClaims(ds.NewID())
			c.IssuedAt = jwt.NewNumericDate(time.Now().Add(-2 * time.Minute))
			c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute))
			return sign(t, priv, c)
		}},
		{"no expiry", func() string {
			c := validClaims(ds.NewID())
			c.ExpiresAt = nil
			return sign(t, priv, c)
		}},
		{"issued in the future", func() string {
			c := validClaims(ds.NewID())
			c.IssuedAt = jwt.NewNumericDate(time.Now().Add(time.Hour))
			return sign(t, priv, c)
		}},
		{"wrong audience", func() string {
			c := validClaims(ds.NewID())
			c.Audience = jwt.ClaimStrings{"someone-else"}
			return sign(t, priv, c)
		}},
		{"wrong issuer", func() string {
			c := validClaims(ds.NewID())
			c.Issuer = "someone-else"
			return sign(t, priv, c)
		}},
		{"bad subject", func() string {
			c := validClaims(ds.NewID())
			c.Subject = "not-a-uuid"
			return sign(t, priv, c)
		}},
		{"no username", func() string {
			c := validClaims(ds.NewID())
			c.Username = " "
			return sign(t, priv, c)
		}},
		{"no ticket id", func() string {
			c := validClaims(ds.NewID())
			c.ID = ""
			return sign(t, priv, c)
		}},
		{"HMAC signed with the public key", func() string {
			s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, validClaims(ds.NewID())).SignedString([]byte(pub))
			if err != nil {
				t.Fatal(err)
			}
			return s
		}},
		{"unsigned", func() string {
			s, err := jwt.NewWithClaims(jwt.SigningMethodNone, validClaims(ds.NewID())).
				SignedString(jwt.UnsafeAllowNoneSignatureType)
			if err != nil {
				t.Fatal(err)
			}
			return s
		}},
		{"party that breaks the rules", func() string {
			c := validClaims(ds.NewID())
			p := party.Default()
			p.Units[0].HP += 5
			c.Party = &p
			return sign(t, priv, c)
		}},
		{"party with a missing unit", func() string {
			c := validClaims(ds.NewID())
			p := party.Default()
			p.Units = p.Units[:5]
			c.Party = &p
			return sign(t, priv, c)
		}},
		{"garbage", func() string { return "not.a.jwt" }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := auth.NewVerifier(pub)
			if _, err := v.Verify(tc.ticket()); !errors.Is(err, auth.ErrInvalidTicket) {
				t.Errorf("err = %v, want ErrInvalidTicket", err)
			}
		})
	}
}

func TestParsePublicKey(t *testing.T) {
	pub, _ := newKey(t)

	got, err := auth.ParsePublicKey(base64.StdEncoding.EncodeToString(pub))
	if err != nil || !got.Equal(pub) {
		t.Fatalf("ParsePublicKey: %v", err)
	}

	for _, bad := range []string{"!!!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, err := auth.ParsePublicKey(bad); !errors.Is(err, auth.ErrInvalidKey) {
			t.Errorf("ParsePublicKey(%q): err = %v, want ErrInvalidKey", bad, err)
		}
	}
}
