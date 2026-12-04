// Package auth issues short-lived access JWTs and creates opaque refresh tokens.
// Decision record: docs/adr/0004-auth.md.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	Issuer          = "goodwind-api"
	Audience        = "goodwind-app"
	AccessTTL       = 15 * time.Minute
	RefreshTTL      = 60 * 24 * time.Hour // sliding: each rotation extends it
	minKeyLen       = 32
	refreshByteSize = 32
)

// ErrInvalidToken is returned for any access-token failure.
var ErrInvalidToken = errors.New("invalid access token")

// Manager signs and verifies access tokens. Previous keys verify during rotation.
type Manager struct {
	signing []byte
	verify  [][]byte
	now     func() time.Time
}

// NewManager requires a key of at least 32 bytes. Previous keys are optional.
func NewManager(key []byte, previous ...[]byte) (*Manager, error) {
	if len(key) < minKeyLen {
		return nil, fmt.Errorf("signing key must be at least %d bytes", minKeyLen)
	}
	verify := [][]byte{key}
	for _, p := range previous {
		if len(p) >= minKeyLen {
			verify = append(verify, p)
		}
	}
	return &Manager{signing: key, verify: verify, now: time.Now}, nil
}

// IssueAccess returns a signed access token for the user and its lifetime in seconds.
func (m *Manager) IssueAccess(userID uuid.UUID) (string, int, error) {
	now := m.now()
	claims := jwt.RegisteredClaims{
		Issuer:    Issuer,
		Subject:   userID.String(),
		Audience:  jwt.ClaimStrings{Audience},
		IssuedAt:  jwt.NewNumericDate(now),
		NotBefore: jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(AccessTTL)),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	s, err := tok.SignedString(m.signing)
	if err != nil {
		return "", 0, err
	}
	return s, int(AccessTTL / time.Second), nil
}

// ParseAccess verifies signature, algorithm, issuer, audience, and expiry, and returns the user ID.
func (m *Manager) ParseAccess(raw string) (uuid.UUID, error) {
	var lastErr error
	for _, key := range m.verify {
		claims := &jwt.RegisteredClaims{}
		_, err := jwt.ParseWithClaims(raw, claims,
			func(*jwt.Token) (any, error) { return key, nil },
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
			jwt.WithIssuer(Issuer),
			jwt.WithAudience(Audience),
			jwt.WithExpirationRequired(),
			jwt.WithTimeFunc(m.now),
			jwt.WithLeeway(5*time.Second),
		)
		if err != nil {
			lastErr = err
			continue
		}
		id, err := uuid.Parse(claims.Subject)
		if err != nil {
			return uuid.Nil, ErrInvalidToken
		}
		return id, nil
	}
	_ = lastErr
	return uuid.Nil, ErrInvalidToken
}

// NewRefreshToken returns a 256-bit opaque token and its SHA-256 hash for storage.
func NewRefreshToken() (raw string, hash []byte, err error) {
	b := make([]byte, refreshByteSize)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, HashRefreshToken(raw), nil
}

// HashRefreshToken is the storage form of a refresh token.
func HashRefreshToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}
