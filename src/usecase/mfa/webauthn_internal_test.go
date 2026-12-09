package mfa

import (
	"app/entity"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebAuthnUserAdapter(t *testing.T) {
	user := &entity.EntityUser{ID: 42, Name: "Ana Freitas", Email: "ana@example.com"}
	adapter := newWebAuthnUser(user, nil)

	assert.Equal(t, []byte("42"), adapter.WebAuthnID())
	assert.Equal(t, "ana@example.com", adapter.WebAuthnName())
	assert.Equal(t, "Ana Freitas", adapter.WebAuthnDisplayName())
	assert.Empty(t, adapter.WebAuthnCredentials())
}

func TestWebAuthnUserAdapter_FallsBackToEmail(t *testing.T) {
	user := &entity.EntityUser{ID: 1, Email: "sem-nome@example.com"}

	assert.Equal(t, "sem-nome@example.com", displayName(user))
}

// repoStub implementa só ListCredentials; os demais métodos ficam nil e não são
// chamados por BeginLogin.
type repoStub struct {
	IRepositoryMFA
	rows []entity.EntityWebAuthnCredential
}

func (r repoStub) ListCredentials(int) ([]entity.EntityWebAuthnCredential, error) {
	return r.rows, nil
}

func newStubService(t *testing.T, rows []entity.EntityWebAuthnCredential) *UseCaseMFA {
	t.Helper()

	service, err := NewService(repoStub{rows: rows}, nil, Config{
		EncryptionKey:     "0123456789abcdef0123456789abcdef",
		WebAuthnRPID:      "localhost",
		WebAuthnRPOrigins: []string{"http://localhost:8080"},
	})
	require.NoError(t, err)

	return service
}

func TestWebAuthnBeginLogin_InvalidStoredCredential(t *testing.T) {
	service := newStubService(t, []entity.EntityWebAuthnCredential{
		{UserID: 1, CredentialID: []byte("id"), CredentialJSON: []byte("{invalido")},
	})

	_, _, err := service.BeginLogin(&entity.EntityUser{ID: 1, Email: "a@b.com", Active: true})

	require.ErrorIs(t, err, entity.ErrInvalidCredential)
}

func TestWebAuthnBeginLogin_NoCredentials(t *testing.T) {
	service := newStubService(t, nil)

	_, _, err := service.BeginLogin(&entity.EntityUser{ID: 1, Email: "a@b.com", Active: true})

	require.ErrorIs(t, err, entity.ErrWebAuthnNotConfigured)
}
