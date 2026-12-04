// Package auth verifies game tickets issued by the content server.
//
// A ticket is a JWT signed with Ed25519 (alg EdDSA). The content server signs
// it with its private key when an authenticated user asks to play; the game
// server verifies it here with the matching public key, without calling the
// content server. The ticket also carries the party the user plays. See
// content-server/app/gameticket for the issuing side.
package auth

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/party"
)

const (
	// Issuer is the expected iss claim.
	Issuer = "content-server"
	// Audience is the expected aud claim.
	Audience = "game-server"

	// clockSkew tolerates small clock differences between the two servers.
	clockSkew = 5 * time.Second
	// maxUsernameLen guards against oversized names in the ticket.
	maxUsernameLen = 64
)

var (
	// ErrInvalidKey is returned when the public key cannot be decoded.
	ErrInvalidKey = errors.New("invalid game ticket public key")
	// ErrInvalidTicket is returned for any ticket that must not be trusted.
	ErrInvalidTicket = errors.New("invalid game ticket")
	// ErrTicketReused is returned when a ticket has already been used.
	ErrTicketReused = errors.New("game ticket already used")
)

// Identity is the verified user behind a connection.
type Identity struct {
	UserID   ds.ID
	Username string
	// Party is the party the user plays. Nil when the ticket carries none:
	// the user then plays the default party.
	Party *party.Party
}

type claims struct {
	jwt.RegisteredClaims

	Username string       `json:"username"`
	Party    *party.Party `json:"party,omitempty"`
}

// Verifier checks game tickets. Each ticket is accepted only once while it
// is valid, so a ticket that leaks (e.g. from a log) cannot be replayed.
type Verifier struct {
	key ed25519.PublicKey
	now func() time.Time

	mu   sync.Mutex
	used map[string]time.Time // jti → expiry
}

// ParsePublicKey decodes a base64-encoded Ed25519 public key.
func ParsePublicKey(s string) (ed25519.PublicKey, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidKey, err)
	}
	if len(b) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%w: must be %d bytes, got %d", ErrInvalidKey, ed25519.PublicKeySize, len(b))
	}

	return ed25519.PublicKey(b), nil
}

// NewVerifier creates a Verifier for tickets signed with the private part of key.
func NewVerifier(key ed25519.PublicKey) *Verifier {
	return &Verifier{
		key:  key,
		now:  time.Now,
		used: make(map[string]time.Time),
	}
}

// Verify checks the ticket's signature, issuer, audience, expiry and that it
// has not been used before, and returns the identity it carries.
func (v *Verifier) Verify(ticket string) (Identity, error) {
	var c claims
	_, err := jwt.ParseWithClaims(ticket, &c,
		func(*jwt.Token) (any, error) { return v.key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
		jwt.WithIssuer(Issuer),
		jwt.WithAudience(Audience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(clockSkew),
		jwt.WithTimeFunc(v.now),
	)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: %w", ErrInvalidTicket, err)
	}

	userID, err := ds.ParseID(c.Subject)
	if err != nil || userID.IsNil() {
		return Identity{}, fmt.Errorf("%w: bad subject", ErrInvalidTicket)
	}

	username := strings.TrimSpace(c.Username)
	if username == "" || len([]rune(username)) > maxUsernameLen {
		return Identity{}, fmt.Errorf("%w: bad username", ErrInvalidTicket)
	}

	if c.ID == "" {
		return Identity{}, fmt.Errorf("%w: missing jti", ErrInvalidTicket)
	}

	// The content server only puts valid parties into tickets; check again
	// so that a ticket from an older or broken issuer cannot bring an
	// impossible party into a match.
	if c.Party != nil && !c.Party.Valid() {
		return Identity{}, fmt.Errorf("%w: party breaks the rules", ErrInvalidTicket)
	}

	err = v.markUsed(c.ID, c.ExpiresAt.Add(clockSkew))
	if err != nil {
		return Identity{}, err
	}

	return Identity{UserID: userID, Username: username, Party: c.Party}, nil
}

// markUsed records jti until it expires. Expired entries are dropped on the
// way, so the map only holds tickets that could still be replayed.
func (v *Verifier) markUsed(jti string, expiresAt time.Time) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	now := v.now()
	for id, exp := range v.used {
		if now.After(exp) {
			delete(v.used, id)
		}
	}

	if _, ok := v.used[jti]; ok {
		return ErrTicketReused
	}
	v.used[jti] = expiresAt

	return nil
}
