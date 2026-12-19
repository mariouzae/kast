package firebaseauth_test

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/riza/kast/internal/firebaseauth"
	"github.com/riza/kast/internal/firebaseauth/firebaseauthtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVerify_ValidToken(t *testing.T) {
	iss := firebaseauthtest.New(t, "proj")
	v := firebaseauth.New("proj", firebaseauth.WithCertsURL(iss.CertsURL))

	tok, err := v.Verify(context.Background(), iss.Token(t, "Ana@Example.com", nil))
	require.NoError(t, err)
	assert.Equal(t, "ana@example.com", tok.Email)
	assert.Equal(t, "uid-Ana@Example.com", tok.UID)
}

func TestVerify_Rejects(t *testing.T) {
	iss := firebaseauthtest.New(t, "proj")
	other := firebaseauthtest.New(t, "proj") // same kid, different key

	cases := map[string]string{
		"wrong audience": iss.Token(t, "a@b.c", func(c jwt.MapClaims, _ map[string]any) { c["aud"] = "other" }),
		"wrong issuer": iss.Token(t, "a@b.c", func(c jwt.MapClaims, _ map[string]any) {
			c["iss"] = "https://securetoken.google.com/other"
		}),
		"expired":       iss.Token(t, "a@b.c", func(c jwt.MapClaims, _ map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() }),
		"no sub":        iss.Token(t, "a@b.c", func(c jwt.MapClaims, _ map[string]any) { c["sub"] = "" }),
		"no email":      iss.Token(t, "", nil),
		"future auth":   iss.Token(t, "a@b.c", func(c jwt.MapClaims, _ map[string]any) { c["auth_time"] = time.Now().Add(time.Hour).Unix() }),
		"unknown kid":   iss.Token(t, "a@b.c", func(_ jwt.MapClaims, h map[string]any) { h["kid"] = "nope" }),
		"bad signature": other.Token(t, "a@b.c", nil),
		"garbage":       "not-a-jwt",
	}
	v := firebaseauth.New("proj", firebaseauth.WithCertsURL(iss.CertsURL))
	for name, tok := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := v.Verify(context.Background(), tok)
			assert.Error(t, err)
		})
	}
}

func TestVerify_NotConfigured(t *testing.T) {
	v := firebaseauth.New("")
	assert.False(t, v.Configured())
	_, err := v.Verify(context.Background(), "x")
	assert.ErrorIs(t, err, firebaseauth.ErrNotConfigured)
}
