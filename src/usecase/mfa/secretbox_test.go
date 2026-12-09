package mfa_test

import (
	"app/config"
	"app/usecase/mfa"
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testMaterial = "0123456789abcdef0123456789abcdef"

func TestSecretBox_RoundTrip(t *testing.T) {
	box, err := mfa.NewSecretBox(testMaterial)
	require.NoError(t, err)

	plain := []byte("otpauth://totp/Go%20Template:tester@example.com?secret=ABC")

	ciphertext, err := box.Encrypt(plain, 7)
	require.NoError(t, err)
	assert.NotEqual(t, plain, ciphertext)

	decrypted, err := box.Decrypt(ciphertext, 7)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(plain, decrypted))
}

func TestSecretBox_WrongUserFails(t *testing.T) {
	box, err := mfa.NewSecretBox(testMaterial)
	require.NoError(t, err)

	ciphertext, err := box.Encrypt([]byte("segredo"), 7)
	require.NoError(t, err)

	_, err = box.Decrypt(ciphertext, 8)
	require.ErrorIs(t, err, mfa.ErrMFAUnavailable)
}

func TestSecretBox_WrongKeyFails(t *testing.T) {
	box, err := mfa.NewSecretBox(testMaterial)
	require.NoError(t, err)

	other, err := mfa.NewSecretBox("abcdef0123456789abcdef0123456789")
	require.NoError(t, err)

	ciphertext, err := box.Encrypt([]byte("segredo"), 1)
	require.NoError(t, err)

	_, err = other.Decrypt(ciphertext, 1)
	require.ErrorIs(t, err, mfa.ErrMFAUnavailable)
}

func TestSecretBox_TruncatedBlobFails(t *testing.T) {
	box, err := mfa.NewSecretBox(testMaterial)
	require.NoError(t, err)

	ciphertext, err := box.Encrypt([]byte("segredo"), 1)
	require.NoError(t, err)

	_, err = box.Decrypt(ciphertext[:5], 1)
	require.ErrorIs(t, err, mfa.ErrMFAUnavailable)
}

func TestSecretBox_NoMaterialFails(t *testing.T) {
	original := config.EnvironmentVariables
	t.Cleanup(func() { config.EnvironmentVariables = original })

	config.EnvironmentVariables.JWT_SECRET_KEY = ""

	_, err := mfa.NewSecretBox("")
	require.ErrorIs(t, err, mfa.ErrMFAUnavailable)
}
