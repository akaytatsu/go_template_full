package mfa

import (
	"app/entity"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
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

func credentialRow(t *testing.T, id uint, aaguid []byte, backupEligible bool, created, updated time.Time) entity.EntityWebAuthnCredential {
	t.Helper()

	blob, err := json.Marshal(webauthn.Credential{
		ID:            []byte{byte(id)},
		Flags:         webauthn.CredentialFlags{UserVerified: true, BackupEligible: backupEligible},
		Authenticator: webauthn.Authenticator{AAGUID: aaguid},
	})
	require.NoError(t, err)

	return entity.EntityWebAuthnCredential{
		ID:             id,
		UserID:         1,
		CredentialID:   []byte{byte(id)},
		CredentialJSON: blob,
		CreatedAt:      created,
		UpdatedAt:      updated,
	}
}

func mustHex(t *testing.T, value string) []byte {
	t.Helper()

	decoded, err := hex.DecodeString(value)
	require.NoError(t, err)

	return decoded
}

func TestListWebAuthnCredentials_DescribesProviderAndSync(t *testing.T) {
	t.Parallel()

	created := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	used := created.Add(48 * time.Hour)

	service := newStubService(t, []entity.EntityWebAuthnCredential{
		credentialRow(t, 1, mustHex(t, "adce000235bcc60a648b0b25f1f05503"), false, created, created),
		credentialRow(t, 2, mustHex(t, "fbfc3007154e4ecc8c0b6e020557d7bd"), true, created, used),
		credentialRow(t, 3, make([]byte, 16), true, created, created),
		credentialRow(t, 4, mustHex(t, "00112233445566778899aabbccddeeff"), false, created, created),
	})

	list, err := service.ListWebAuthnCredentials(1)
	require.NoError(t, err)
	require.Len(t, list, 4)

	assert.Equal(t, entity.WebAuthnCredentialInfo{ID: 1, Provider: "Chrome no Mac", CreatedAt: created}, list[0])
	assert.Equal(t, entity.WebAuthnCredentialInfo{
		ID: 2, Provider: "Keychain do iCloud", Synced: true, CreatedAt: created, LastUsedAt: used,
	}, list[1])
	assert.Equal(t, "Chave de acesso", list[2].Provider)
	assert.True(t, list[2].Synced)
	assert.Equal(t, "Chave de acesso", list[3].Provider)
	assert.False(t, list[3].Synced)
	assert.True(t, list[3].LastUsedAt.IsZero())
}

func TestListWebAuthnCredentials_InvalidStoredCredential(t *testing.T) {
	t.Parallel()

	service := newStubService(t, []entity.EntityWebAuthnCredential{
		{UserID: 1, CredentialID: []byte("id"), CredentialJSON: []byte("{invalido")},
	})

	_, err := service.ListWebAuthnCredentials(1)

	require.ErrorIs(t, err, entity.ErrInvalidCredential)
}
