package mfa_test

import (
	"app/entity"
	"app/usecase/mfa"
	"testing"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeRepo é um repositório MFA em memória para os testes de fluxo TOTP.
type fakeRepo struct {
	totp  *entity.EntityUserTOTP
	creds []entity.EntityWebAuthnCredential
	users map[int]*entity.EntityUser
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{users: make(map[int]*entity.EntityUser)}
}

func (r *fakeRepo) GetTOTP(userID int) (*entity.EntityUserTOTP, error) {
	if r.totp == nil || r.totp.UserID != userID {
		return nil, nil
	}

	copy := *r.totp

	return &copy, nil
}

func (r *fakeRepo) UpsertPendingTOTP(userID int, cipher []byte) error {
	if r.totp != nil && r.totp.UserID == userID && r.totp.Confirmed {
		return entity.ErrTOTPAlreadyConfirmed
	}

	r.totp = &entity.EntityUserTOTP{UserID: userID, SecretCipher: cipher}

	return nil
}

func (r *fakeRepo) ConfirmTOTP(userID int, counter int64) (bool, error) {
	if r.totp == nil || r.totp.UserID != userID {
		return false, nil
	}

	if r.totp.Confirmed && r.totp.LastUsedCounter >= counter {
		return false, nil
	}

	r.totp.Confirmed = true
	r.totp.LastUsedCounter = counter

	return true, nil
}

func (r *fakeRepo) DeleteTOTP(userID int) error {
	if r.totp != nil && r.totp.UserID == userID {
		r.totp = nil
	}

	return nil
}

func (r *fakeRepo) ListCredentials(userID int) ([]entity.EntityWebAuthnCredential, error) {
	result := make([]entity.EntityWebAuthnCredential, 0, len(r.creds))

	for _, cred := range r.creds {
		if cred.UserID == userID {
			result = append(result, cred)
		}
	}

	return result, nil
}

func (r *fakeRepo) GetCredentialByCredentialID(credID []byte) (*entity.EntityWebAuthnCredential, error) {
	for _, cred := range r.creds {
		if string(cred.CredentialID) == string(credID) {
			copy := cred

			return &copy, nil
		}
	}

	return nil, nil
}

func (r *fakeRepo) CreateCredential(row *entity.EntityWebAuthnCredential) error {
	r.creds = append(r.creds, *row)

	return nil
}

func (r *fakeRepo) UpdateCredentialAfterAssertion(
	credID []byte,
	expectedSignCount uint32,
	jsonBlob []byte,
	newSignCount uint32,
) (bool, error) {
	for i := range r.creds {
		if string(r.creds[i].CredentialID) == string(credID) && r.creds[i].SignCount == expectedSignCount {
			r.creds[i].CredentialJSON = jsonBlob
			r.creds[i].SignCount = newSignCount

			return true, nil
		}
	}

	return false, nil
}

func (r *fakeRepo) GetStatus(userID int) (entity.MFAStatus, error) {
	status := entity.MFAStatus{}

	if r.totp != nil && r.totp.UserID == userID && r.totp.Confirmed {
		status.TOTPConfirmed = true
	}

	for _, cred := range r.creds {
		if cred.UserID == userID {
			status.WebAuthnCount++
		}
	}

	return status, nil
}

func (r *fakeRepo) MFAConfirmed(userID int) (bool, error) {
	status, err := r.GetStatus(userID)

	return status.Confirmed(), err
}

func (r *fakeRepo) MFAStatuses(userIDs []int) (map[int]entity.MFAStatus, error) {
	statuses := make(map[int]entity.MFAStatus, len(userIDs))
	for _, id := range userIDs {
		status, err := r.GetStatus(id)
		if err != nil {
			return nil, err
		}

		statuses[id] = status
	}

	return statuses, nil
}

func (r *fakeRepo) ResetUserMFA(userID int) error {
	if r.totp != nil && r.totp.UserID == userID {
		r.totp = nil
	}

	filtered := r.creds[:0]
	for _, cred := range r.creds {
		if cred.UserID != userID {
			filtered = append(filtered, cred)
		}
	}
	r.creds = filtered

	return nil
}

func (r *fakeRepo) GetUser(id int) (*entity.EntityUser, error) {
	user, ok := r.users[id]
	if !ok {
		return nil, nil
	}

	return user, nil
}

func newMFAService(t *testing.T) (*mfa.UseCaseMFA, *fakeRepo) {
	t.Helper()

	repo := newFakeRepo()

	service, err := mfa.NewService(repo, repo, mfa.Config{
		EncryptionKey:     testMaterial,
		TOTPIssuer:        "Teste",
		WebAuthnRPID:      "localhost",
		WebAuthnRPOrigins: []string{"http://localhost:8080"},
	})
	require.NoError(t, err)

	return service, repo
}

func generateCode(t *testing.T, secret string, at time.Time) string {
	t.Helper()

	code, err := totp.GenerateCodeCustom(secret, at, totp.ValidateOpts{
		Period:    30,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	require.NoError(t, err)

	return code
}

func setupTOTP(t *testing.T) (*mfa.UseCaseMFA, *fakeRepo, *otp.Key) {
	t.Helper()

	service, repo := newMFAService(t)

	key, err := service.GenerateTOTPSecret(1, "user@example.com")
	require.NoError(t, err)
	require.NotNil(t, repo.totp)
	assert.False(t, repo.totp.Confirmed)

	return service, repo, key
}

func TestTOTP_GenerateAndConfirm(t *testing.T) {
	service, repo, key := setupTOTP(t)

	code := generateCode(t, key.Secret(), time.Now())
	require.NoError(t, service.ConfirmTOTP(1, code))

	assert.True(t, repo.totp.Confirmed)
	assert.NotZero(t, repo.totp.LastUsedCounter)
}

func TestTOTP_AcceptsAdjacentWindows(t *testing.T) {
	for name, offset := range map[string]time.Duration{
		"anterior":  -30 * time.Second,
		"posterior": 30 * time.Second,
	} {
		t.Run(name, func(t *testing.T) {
			service, _, key := setupTOTP(t)

			code := generateCode(t, key.Secret(), time.Now().Add(offset))
			require.NoError(t, service.ConfirmTOTP(1, code))
		})
	}
}

func TestTOTP_RejectsOutsideWindow(t *testing.T) {
	service, _, key := setupTOTP(t)

	code := generateCode(t, key.Secret(), time.Now().Add(2*time.Minute))
	assert.ErrorIs(t, service.ConfirmTOTP(1, code), entity.ErrInvalidTOTP)
}

func TestTOTP_RejectsMalformedCode(t *testing.T) {
	service, _, _ := setupTOTP(t)

	for _, code := range []string{"", "12345", "1234567", "abcdef", "12 34 "} {
		assert.ErrorIs(t, service.ConfirmTOTP(1, code), entity.ErrInvalidTOTP)
	}
}

func TestTOTP_VerifyRejectsReplay(t *testing.T) {
	service, _, key := setupTOTP(t)

	code := generateCode(t, key.Secret(), time.Now())
	require.NoError(t, service.ConfirmTOTP(1, code))

	// O mesmo código (mesmo contador) já foi consumido.
	assert.ErrorIs(t, service.VerifyTOTP(1, code), entity.ErrInvalidTOTP)
}

func TestTOTP_VerifyAdvancesCounter(t *testing.T) {
	service, repo, key := setupTOTP(t)

	first := generateCode(t, key.Secret(), time.Now())
	require.NoError(t, service.ConfirmTOTP(1, first))
	initial := repo.totp.LastUsedCounter

	next := generateCode(t, key.Secret(), time.Now().Add(30*time.Second))
	require.NoError(t, service.VerifyTOTP(1, next))

	assert.Greater(t, repo.totp.LastUsedCounter, initial)
}

func TestTOTP_QRDecodesStoredSecret(t *testing.T) {
	service, _, _ := setupTOTP(t)

	img, err := service.GetTOTPQR(1)
	require.NoError(t, err)
	require.NotNil(t, img)
	assert.Equal(t, 256, img.Bounds().Dx())
}

func TestTOTP_ConfirmedSecretIsNotOverwritten(t *testing.T) {
	service, _, key := setupTOTP(t)

	require.NoError(t, service.ConfirmTOTP(1, generateCode(t, key.Secret(), time.Now())))

	_, err := service.GenerateTOTPSecret(1, "user@example.com")
	assert.ErrorIs(t, err, entity.ErrTOTPAlreadyConfirmed)
}
