package usecase_account_test

import (
	"app/entity"
	"app/mocks"
	usecase_account "app/usecase/account"
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"gorm.io/gorm"
)

const testBaseURL = "https://app.example.com"

func newService(repo usecase_account.IRepositoryAccount, notifier usecase_account.EmailNotifier) *usecase_account.UseCaseAccount {
	return usecase_account.NewService(repo, notifier, usecase_account.Config{
		BaseURL:          testBaseURL,
		ActivationTTL:    time.Hour,
		PasswordResetTTL: 30 * time.Minute,
	})
}

func pendingUser() *entity.EntityUser {
	return &entity.EntityUser{
		ID:                7,
		Name:              "Maria",
		Email:             "maria@example.com",
		Active:            true,
		ActivationPending: true,
		MFAEpoch:          2,
	}
}

func newToken(purpose entity.ActionTokenPurpose) (raw string, token *entity.EntityUserActionToken) {
	rawToken, hash, err := entity.NewActionToken()
	if err != nil {
		panic(err)
	}

	return rawToken, &entity.EntityUserActionToken{
		ID:        3,
		UserID:    7,
		Purpose:   purpose,
		TokenHash: hash,
		ExpiresAt: time.Now().Add(time.Hour),
		CreatedAt: time.Now(),
	}
}

func TestStartActivationStoresHashAndSendsLink(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	notifier := mocks.NewMockEmailNotifier(ctrl)
	user := pendingUser()

	var storedHash string
	var sentRaw string

	repo.EXPECT().LastUserActionTokenAt(7, "activation").Return(time.Time{}, nil)
	repo.EXPECT().InvalidateUserActionTokens(7, "activation").Return(nil)
	repo.EXPECT().CreateUserActionToken(gomock.Any()).DoAndReturn(
		func(token *entity.EntityUserActionToken) error {
			assert.Equal(t, 7, token.UserID)
			assert.Equal(t, entity.ActionTokenActivation, token.Purpose)
			assert.Len(t, token.TokenHash, 64)
			assert.WithinDuration(t, time.Now().Add(time.Hour), token.ExpiresAt, time.Minute)
			storedHash = token.TokenHash

			return nil
		})

	notifier.EXPECT().SendActivation(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, got entity.EntityUser, actionURL string, expiresAt time.Time) error {
			assert.Equal(t, "maria@example.com", got.Email)
			assert.WithinDuration(t, time.Now().Add(time.Hour), expiresAt, time.Minute)

			parsed, err := url.Parse(actionURL)
			require.NoError(t, err)
			assert.Equal(t, "https://app.example.com", parsed.Scheme+"://"+parsed.Host)
			assert.Equal(t, "/activate", parsed.Path)

			sentRaw = parsed.Query().Get("token")
			assert.True(t, entity.IsValidActionTokenFormat(sentRaw))

			return nil
		})

	err := newService(repo, notifier).StartActivation(context.Background(), user)
	require.NoError(t, err)
	assert.NotEmpty(t, sentRaw)
	assert.Equal(t, storedHash, entity.HashActionToken(sentRaw))
}

func TestStartActivationRejectsNonPendingAccount(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	user := pendingUser()
	user.ActivationPending = false

	err := newService(mocks.NewMockIRepositoryAccount(ctrl), mocks.NewMockEmailNotifier(ctrl)).
		StartActivation(context.Background(), user)

	assert.ErrorIs(t, err, usecase_account.ErrActivationNotPending)
}

func TestStartActivationRespectsCooldown(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	repo.EXPECT().LastUserActionTokenAt(7, "activation").Return(time.Now(), nil)

	err := newService(repo, mocks.NewMockEmailNotifier(ctrl)).
		StartActivation(context.Background(), pendingUser())

	assert.ErrorIs(t, err, usecase_account.ErrRecentlySent)
}

func TestIssueInvalidatesTokenWhenSendFails(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	notifier := mocks.NewMockEmailNotifier(ctrl)

	repo.EXPECT().LastUserActionTokenAt(7, "activation").Return(time.Time{}, nil)
	repo.EXPECT().InvalidateUserActionTokens(7, "activation").Return(nil)
	repo.EXPECT().CreateUserActionToken(gomock.Any()).DoAndReturn(
		func(token *entity.EntityUserActionToken) error {
			token.ID = 42

			return nil
		})
	repo.EXPECT().InvalidateUserActionToken(42).Return(nil)
	notifier.EXPECT().SendActivation(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(errors.New("smtp fora"))

	err := newService(repo, notifier).StartActivation(context.Background(), pendingUser())

	require.Error(t, err)
}

func TestValidateTokenRejectsMalformedInputWithoutDatabase(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	_, _, err := newService(mocks.NewMockIRepositoryAccount(ctrl), mocks.NewMockEmailNotifier(ctrl)).
		ValidateToken(context.Background(), "abc", entity.ActionTokenActivation)

	assert.ErrorIs(t, err, entity.ErrInvalidActionToken)
}

func TestValidateTokenAcceptsPendingActivation(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	raw, token := newToken(entity.ActionTokenActivation)

	repo.EXPECT().GetUserActionTokenByHash(token.TokenHash).Return(token, nil)
	repo.EXPECT().GetByID(7).Return(pendingUser(), nil)

	user, expiresAt, err := newService(repo, mocks.NewMockEmailNotifier(ctrl)).
		ValidateToken(context.Background(), raw, entity.ActionTokenActivation)

	require.NoError(t, err)
	assert.Equal(t, 7, user.ID)
	assert.WithinDuration(t, token.ExpiresAt, expiresAt, time.Second)
}

func TestValidateTokenRejectsUsedExpiredAndWrongPurpose(t *testing.T) {
	usedAt := time.Now()

	cases := map[string]func(token *entity.EntityUserActionToken){
		"usado": func(token *entity.EntityUserActionToken) {
			token.UsedAt = &usedAt
		},
		"expirado": func(token *entity.EntityUserActionToken) {
			token.ExpiresAt = time.Now().Add(-time.Minute)
		},
		"outro propósito": func(token *entity.EntityUserActionToken) {
			token.Purpose = entity.ActionTokenPasswordReset
		},
	}

	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			repo := mocks.NewMockIRepositoryAccount(ctrl)
			raw, token := newToken(entity.ActionTokenActivation)
			mutate(token)

			repo.EXPECT().GetUserActionTokenByHash(token.TokenHash).Return(token, nil)

			_, _, err := newService(repo, mocks.NewMockEmailNotifier(ctrl)).
				ValidateToken(context.Background(), raw, entity.ActionTokenActivation)

			assert.ErrorIs(t, err, entity.ErrInvalidActionToken)
		})
	}
}

func TestValidateTokenRejectsAlreadyActivatedAccount(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	raw, token := newToken(entity.ActionTokenActivation)
	user := pendingUser()
	user.ActivationPending = false

	repo.EXPECT().GetUserActionTokenByHash(token.TokenHash).Return(token, nil)
	repo.EXPECT().GetByID(7).Return(user, nil)

	_, _, err := newService(repo, mocks.NewMockEmailNotifier(ctrl)).
		ValidateToken(context.Background(), raw, entity.ActionTokenActivation)

	assert.ErrorIs(t, err, entity.ErrInvalidActionToken)
}

func TestValidateTokenUnknownUserCountsAsInvalidToken(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	raw, token := newToken(entity.ActionTokenActivation)

	repo.EXPECT().GetUserActionTokenByHash(token.TokenHash).Return(token, nil)
	repo.EXPECT().GetByID(7).Return(nil, gorm.ErrRecordNotFound)

	_, _, err := newService(repo, mocks.NewMockEmailNotifier(ctrl)).
		ValidateToken(context.Background(), raw, entity.ActionTokenActivation)

	assert.ErrorIs(t, err, entity.ErrInvalidActionToken)
}

func TestActivateSetsPasswordClearsFlagsAndConsumesToken(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	raw, token := newToken(entity.ActionTokenActivation)
	user := pendingUser()

	repo.EXPECT().GetUserActionTokenByHash(token.TokenHash).Return(token, nil)
	repo.EXPECT().GetByID(7).Return(user, nil)
	repo.EXPECT().CompleteUserActionToken(3, gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ int, saved *entity.EntityUser, _ time.Time) (bool, error) {
			assert.False(t, saved.ActivationPending)
			assert.False(t, saved.MustChangePassword)
			assert.Equal(t, 3, saved.MFAEpoch)
			assert.NoError(t, saved.ValidatePassword("nova-senha-123"))

			return true, nil
		})
	repo.EXPECT().InvalidateUserActionTokens(7, "").Return(nil)

	activated, err := newService(repo, mocks.NewMockEmailNotifier(ctrl)).
		Activate(context.Background(), raw, "nova-senha-123", "nova-senha-123")

	require.NoError(t, err)
	assert.Equal(t, 3, activated.MFAEpoch)
}

func TestActivateRejectsPasswordMismatchBeforeConsuming(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	raw, token := newToken(entity.ActionTokenActivation)

	repo.EXPECT().GetUserActionTokenByHash(token.TokenHash).Return(token, nil)
	repo.EXPECT().GetByID(7).Return(pendingUser(), nil)

	_, err := newService(repo, mocks.NewMockEmailNotifier(ctrl)).
		Activate(context.Background(), raw, "nova-senha-123", "outra-senha-123")

	assert.ErrorIs(t, err, usecase_account.ErrPasswordMismatch)
}

func TestResetPasswordBumpsEpochAndKeepsMFAFlags(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	raw, token := newToken(entity.ActionTokenPasswordReset)
	user := pendingUser()
	user.ActivationPending = false
	user.MustChangePassword = true

	repo.EXPECT().GetUserActionTokenByHash(token.TokenHash).Return(token, nil)
	repo.EXPECT().GetByID(7).Return(user, nil)
	repo.EXPECT().CompleteUserActionToken(3, gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ int, saved *entity.EntityUser, _ time.Time) (bool, error) {
			assert.False(t, saved.ActivationPending)
			assert.False(t, saved.MustChangePassword)
			assert.Equal(t, 3, saved.MFAEpoch)
			assert.NoError(t, saved.ValidatePassword("nova-senha-123"))

			return true, nil
		})
	repo.EXPECT().InvalidateUserActionTokens(7, "").Return(nil)

	err := newService(repo, mocks.NewMockEmailNotifier(ctrl)).
		ResetPassword(context.Background(), raw, "nova-senha-123", "nova-senha-123")

	require.NoError(t, err)
}

func TestSendPasswordResetRejectsPendingAccount(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	repo.EXPECT().GetByID(7).Return(pendingUser(), nil)

	err := newService(repo, mocks.NewMockEmailNotifier(ctrl)).
		SendPasswordReset(context.Background(), 7)

	assert.ErrorIs(t, err, usecase_account.ErrActivationNotPending)
}

func TestChangeRequiredPasswordNeedsTheFlag(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	user := pendingUser()
	user.ActivationPending = false
	user.MustChangePassword = false

	repo.EXPECT().GetByID(7).Return(user, nil)

	_, err := newService(repo, mocks.NewMockEmailNotifier(ctrl)).
		ChangeRequiredPassword(context.Background(), 7, "nova-senha-123", "nova-senha-123")

	assert.ErrorIs(t, err, usecase_account.ErrPasswordChangeNotRequired)
}

func TestChangeRequiredPasswordUpdatesAndInvalidatesTokens(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	user := pendingUser()
	user.MustChangePassword = true

	repo.EXPECT().GetByID(7).Return(user, nil)
	repo.EXPECT().UpdateUser(gomock.Any()).DoAndReturn(func(saved *entity.EntityUser) error {
		assert.False(t, saved.MustChangePassword)
		assert.False(t, saved.ActivationPending)
		assert.Equal(t, 3, saved.MFAEpoch)
		assert.NoError(t, saved.ValidatePassword("nova-senha-123"))

		return nil
	})
	repo.EXPECT().InvalidateUserActionTokens(7, "").Return(nil)

	updated, err := newService(repo, mocks.NewMockEmailNotifier(ctrl)).
		ChangeRequiredPassword(context.Background(), 7, "nova-senha-123", "nova-senha-123")

	require.NoError(t, err)
	assert.Equal(t, 3, updated.MFAEpoch)
}

func TestChangeRequiredPasswordRejectsMismatch(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	user := pendingUser()
	user.MustChangePassword = true

	repo.EXPECT().GetByID(7).Return(user, nil)

	_, err := newService(repo, mocks.NewMockEmailNotifier(ctrl)).
		ChangeRequiredPassword(context.Background(), 7, "nova-senha-123", "outra-senha-123")

	assert.ErrorIs(t, err, usecase_account.ErrPasswordMismatch)
}

func TestSendPasswordResetUsesResetPath(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	notifier := mocks.NewMockEmailNotifier(ctrl)
	user := pendingUser()
	user.ActivationPending = false

	repo.EXPECT().GetByID(7).Return(user, nil)
	repo.EXPECT().LastUserActionTokenAt(7, "password_reset").Return(time.Time{}, nil)
	repo.EXPECT().InvalidateUserActionTokens(7, "password_reset").Return(nil)
	repo.EXPECT().CreateUserActionToken(gomock.Any()).Return(nil)

	notifier.EXPECT().SendPasswordReset(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, _ entity.EntityUser, actionURL string, _ time.Time) error {
			parsed, err := url.Parse(actionURL)
			require.NoError(t, err)
			assert.Equal(t, "/reset-password", parsed.Path)
			assert.NotEmpty(t, parsed.Query().Get("token"))

			return nil
		})

	err := newService(repo, notifier).SendPasswordReset(context.Background(), 7)

	require.NoError(t, err)
}

// activeUserWithPassword devolve um usuário ativo cuja senha atual é
// "senha-atual-123" (bcrypt barato pelo TestMain).
func activeUserWithPassword(t *testing.T) *entity.EntityUser {
	t.Helper()

	user := pendingUser()
	user.ActivationPending = false
	require.NoError(t, user.UpdatePassword("senha-atual-123"))

	return user
}

func TestChangeOwnPasswordUpdatesAndBumpsEpoch(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	user := activeUserWithPassword(t)
	user.MustChangePassword = true

	repo.EXPECT().GetByID(7).Return(user, nil)
	repo.EXPECT().UpdateUser(gomock.Any()).DoAndReturn(func(saved *entity.EntityUser) error {
		assert.False(t, saved.MustChangePassword)
		assert.Equal(t, 3, saved.MFAEpoch)
		require.NoError(t, saved.ValidatePassword("nova-senha-123"))
		assert.Error(t, saved.ValidatePassword("senha-atual-123"))

		return nil
	})
	repo.EXPECT().InvalidateUserActionTokens(7, "").Return(nil)

	updated, err := newService(repo, mocks.NewMockEmailNotifier(ctrl)).
		ChangeOwnPassword(context.Background(), 7, "senha-atual-123", "nova-senha-123", "nova-senha-123")

	require.NoError(t, err)
	assert.Equal(t, 3, updated.MFAEpoch)
}

func TestChangeOwnPasswordRejectsInvalidInput(t *testing.T) {
	cases := []struct {
		name     string
		current  string
		password string
		confirm  string
		want     error
	}{
		{"senha atual errada", "errada-123", "nova-senha-123", "nova-senha-123", usecase_account.ErrCurrentPasswordInvalid},
		{"confirmação diferente", "senha-atual-123", "nova-senha-123", "outra-senha-123", usecase_account.ErrPasswordMismatch},
		{"nova igual à atual", "senha-atual-123", "senha-atual-123", "senha-atual-123", usecase_account.ErrPasswordUnchanged},
		{"nova curta demais", "senha-atual-123", "curta", "curta", nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			repo := mocks.NewMockIRepositoryAccount(ctrl)
			repo.EXPECT().GetByID(7).Return(activeUserWithPassword(t), nil)

			_, err := newService(repo, mocks.NewMockEmailNotifier(ctrl)).
				ChangeOwnPassword(context.Background(), 7, tc.current, tc.password, tc.confirm)

			require.Error(t, err)
			if tc.want != nil {
				assert.ErrorIs(t, err, tc.want)
			}
		})
	}
}

func TestChangeOwnPasswordRejectsInactiveAccount(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryAccount(ctrl)
	user := activeUserWithPassword(t)
	user.Active = false

	repo.EXPECT().GetByID(7).Return(user, nil)

	_, err := newService(repo, mocks.NewMockEmailNotifier(ctrl)).
		ChangeOwnPassword(context.Background(), 7, "senha-atual-123", "nova-senha-123", "nova-senha-123")

	assert.ErrorIs(t, err, usecase_account.ErrAccountInactive)
}
