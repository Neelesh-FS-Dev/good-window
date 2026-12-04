package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var key = []byte("auth-test-signing-key-at-least-32-bytes")

func TestAccessTokenRoundTrip(t *testing.T) {
	m, _ := NewManager(key)
	id := uuid.New()
	tok, expires, err := m.IssueAccess(id)
	if err != nil {
		t.Fatal(err)
	}
	if expires != 900 {
		t.Fatalf("expires = %d, want 900", expires)
	}
	got, err := m.ParseAccess(tok)
	if err != nil || got != id {
		t.Fatalf("parse = %v, %v; want %v", got, err, id)
	}
}

func TestAccessTokenExpires(t *testing.T) {
	m, _ := NewManager(key)
	id := uuid.New()
	tok, _, _ := m.IssueAccess(id)
	m.now = func() time.Time { return time.Now().Add(AccessTTL + time.Minute) }
	if _, err := m.ParseAccess(tok); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expired token accepted: %v", err)
	}
}

func TestRejectsWrongAudienceIssuerAndAlg(t *testing.T) {
	m, _ := NewManager(key)
	id := uuid.New().String()
	now := time.Now()
	base := jwt.RegisteredClaims{
		Subject: id, Issuer: Issuer, Audience: jwt.ClaimStrings{Audience},
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
	}
	signed := func(c jwt.RegisteredClaims) string {
		s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	wrongAud := base
	wrongAud.Audience = jwt.ClaimStrings{"someone-else"}
	if _, err := m.ParseAccess(signed(wrongAud)); err == nil {
		t.Fatal("wrong audience accepted")
	}
	wrongIss := base
	wrongIss.Issuer = "evil"
	if _, err := m.ParseAccess(signed(wrongIss)); err == nil {
		t.Fatal("wrong issuer accepted")
	}
	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, base).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := m.ParseAccess(none); err == nil {
		t.Fatal("alg=none accepted")
	}
	otherKey, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, base).SignedString([]byte("a-different-key-that-is-32-bytes-x"))
	if _, err := m.ParseAccess(otherKey); err == nil {
		t.Fatal("token signed with another key accepted")
	}
}

func TestPreviousKeyVerifiesDuringRotation(t *testing.T) {
	old := []byte("the-previous-signing-key-32-bytes-ok")
	oldMgr, _ := NewManager(old)
	tok, _, _ := oldMgr.IssueAccess(uuid.New())

	newMgr, _ := NewManager([]byte("the-current-signing-key-32-bytes-ok"), old)
	if _, err := newMgr.ParseAccess(tok); err != nil {
		t.Fatalf("token from previous key rejected during rotation: %v", err)
	}
}

func TestShortKeyRejected(t *testing.T) {
	if _, err := NewManager([]byte("too-short")); err == nil {
		t.Fatal("short key accepted")
	}
}

func TestRefreshTokenHashing(t *testing.T) {
	raw, hash, err := NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 43 {
		t.Fatalf("refresh token too short: %d", len(raw))
	}
	if string(HashRefreshToken(raw)) != string(hash) {
		t.Fatal("stored hash does not match")
	}
	raw2, _, _ := NewRefreshToken()
	if raw == raw2 {
		t.Fatal("refresh tokens collide")
	}
}
