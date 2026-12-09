package web_test

import (
	"app/config"
	"app/web"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const waTestSecret = "0123456789abcdef0123456789abcdef"

func withWASecret(t *testing.T) {
	t.Helper()

	original := config.EnvironmentVariables
	t.Cleanup(func() { config.EnvironmentVariables = original })

	config.EnvironmentVariables.JWT_SECRET_KEY = waTestSecret
}

func TestWASession_RoundTrip(t *testing.T) {
	withWASecret(t)

	session := web.WASession{
		Data: webauthn.SessionData{
			Challenge: "desafio",
			Expires:   time.Now().Add(time.Minute),
		},
		Flow:    "verify",
		UserID:  7,
		Epoch:   2,
		Expires: time.Now().Add(time.Minute),
	}

	encoded, err := web.EncodeWASession(session)
	require.NoError(t, err)
	require.NotEmpty(t, encoded)

	decoded, err := web.DecodeWASession(encoded)
	require.NoError(t, err)

	assert.Equal(t, "verify", decoded.Flow)
	assert.Equal(t, 7, decoded.UserID)
	assert.Equal(t, 2, decoded.Epoch)
	assert.Equal(t, "desafio", decoded.Data.Challenge)
}

func TestWASession_RejectsTampering(t *testing.T) {
	withWASecret(t)

	session := web.WASession{
		Data:    webauthn.SessionData{Challenge: "x"},
		Flow:    "login",
		Expires: time.Now().Add(time.Minute),
	}

	encoded, err := web.EncodeWASession(session)
	require.NoError(t, err)

	tampered := "A" + encoded[1:]
	_, err = web.DecodeWASession(tampered)
	require.ErrorIs(t, err, web.ErrInvalidWASession)

	_, err = web.DecodeWASession("sem-assinatura")
	require.ErrorIs(t, err, web.ErrInvalidWASession)
}

func TestWASession_RejectsExpired(t *testing.T) {
	withWASecret(t)

	session := web.WASession{
		Data:    webauthn.SessionData{Challenge: "x"},
		Flow:    "login",
		Expires: time.Now().Add(-time.Minute),
	}

	encoded, err := web.EncodeWASession(session)
	require.NoError(t, err)

	_, err = web.DecodeWASession(encoded)
	require.ErrorIs(t, err, web.ErrInvalidWASession)
}

func TestWASession_RejectsOtherSecret(t *testing.T) {
	withWASecret(t)

	session := web.WASession{
		Data:    webauthn.SessionData{Challenge: "x"},
		Flow:    "login",
		Expires: time.Now().Add(time.Minute),
	}

	encoded, err := web.EncodeWASession(session)
	require.NoError(t, err)

	config.EnvironmentVariables.JWT_SECRET_KEY = "abcdef0123456789abcdef0123456789"

	_, err = web.DecodeWASession(encoded)
	require.ErrorIs(t, err, web.ErrInvalidWASession)
}
