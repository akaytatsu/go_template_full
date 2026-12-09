package main

import (
	"app/entity"
	"app/mocks"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"gorm.io/gorm"
)

func TestEnsureDevUser_CreatesWhenMissing(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	var created *entity.EntityUser

	userRepo := mocks.NewMockIRepositoryUser(ctrl)
	mfaRepo := mocks.NewMockIRepositoryMFA(ctrl)

	userRepo.EXPECT().GetByMail("root@root.com").Return(nil, gorm.ErrRecordNotFound)
	userRepo.EXPECT().CreateUser(gomock.Any()).
		DoAndReturn(func(user *entity.EntityUser) error {
			user.ID = 42
			created = user

			return nil
		})
	mfaRepo.EXPECT().ResetUserMFA(42).Return(nil)

	err := ensureDevUser(userRepo, mfaRepo, "Root", "root@root.com", "root")
	require.NoError(t, err)
	require.NotNil(t, created)

	assert.Equal(t, "Root", created.Name)
	assert.Equal(t, "root@root.com", created.Email)
	assert.True(t, created.IsAdmin)
	assert.True(t, created.Active)

	// A senha vai para o banco hasheada uma única vez e precisa autenticar.
	assert.NotEqual(t, "root", created.Password)
	assert.NoError(t, created.ValidatePassword("root"))
}

func TestEnsureDevUser_CreatesWhenLookupReturnsNothing(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	var created *entity.EntityUser

	userRepo := mocks.NewMockIRepositoryUser(ctrl)
	mfaRepo := mocks.NewMockIRepositoryMFA(ctrl)

	// Defesa: mesmo um (nil, nil) inesperado cai no caminho de criação.
	userRepo.EXPECT().GetByMail("root@root.com").Return(nil, nil)
	userRepo.EXPECT().CreateUser(gomock.Any()).
		DoAndReturn(func(user *entity.EntityUser) error {
			user.ID = 9
			created = user

			return nil
		})
	mfaRepo.EXPECT().ResetUserMFA(9).Return(nil)

	err := ensureDevUser(userRepo, mfaRepo, "Root", "root@root.com", "root")
	require.NoError(t, err)
	require.NotNil(t, created)
	assert.Equal(t, 9, created.ID)
}

func TestEnsureDevUser_UpdatesExistingBeforeReset(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	existing := &entity.EntityUser{
		ID:       7,
		Name:     "Antigo",
		Email:    "root@root.com",
		Password: "hash-antigo",
		IsAdmin:  false,
		Active:   false,
		MFAEpoch: 3,
	}

	userRepo := mocks.NewMockIRepositoryUser(ctrl)
	mfaRepo := mocks.NewMockIRepositoryMFA(ctrl)

	userRepo.EXPECT().GetByMail("root@root.com").Return(existing, nil)

	var updated *entity.EntityUser

	updateCall := userRepo.EXPECT().UpdateUser(gomock.Any()).
		DoAndReturn(func(user *entity.EntityUser) error {
			updated = user

			return nil
		})
	resetCall := mfaRepo.EXPECT().ResetUserMFA(7).Return(nil)

	// Prova que o Save (que grava a coluna mfa_epoch) acontece antes do
	// incremento feito pelo reset.
	gomock.InOrder(updateCall, resetCall)

	err := ensureDevUser(userRepo, mfaRepo, "Root", "root@root.com", "root")
	require.NoError(t, err)
	require.NotNil(t, updated)

	assert.Equal(t, 7, updated.ID)
	assert.Equal(t, "Root", updated.Name)
	assert.Equal(t, 3, updated.MFAEpoch)
	assert.True(t, updated.IsAdmin)
	assert.True(t, updated.Active)
	assert.NoError(t, updated.ValidatePassword("root"))
}

func TestEnsureDevUser_PropagatesLookupError(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	lookupErr := errors.New("db indisponível")

	userRepo := mocks.NewMockIRepositoryUser(ctrl)
	mfaRepo := mocks.NewMockIRepositoryMFA(ctrl)

	userRepo.EXPECT().GetByMail("root@root.com").Return(nil, lookupErr)

	// Sem EXPECT de CreateUser, UpdateUser ou ResetUserMFA: o gomock falha se
	// algum deles for chamado.
	err := ensureDevUser(userRepo, mfaRepo, "Root", "root@root.com", "root")

	assert.ErrorIs(t, err, lookupErr)
}

func TestEnsureDevUser_PropagatesCreateError(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	createErr := errors.New("violação de unicidade")

	userRepo := mocks.NewMockIRepositoryUser(ctrl)
	mfaRepo := mocks.NewMockIRepositoryMFA(ctrl)

	userRepo.EXPECT().GetByMail("root@root.com").Return(nil, gorm.ErrRecordNotFound)
	userRepo.EXPECT().CreateUser(gomock.Any()).Return(createErr)

	err := ensureDevUser(userRepo, mfaRepo, "Root", "root@root.com", "root")

	assert.ErrorIs(t, err, createErr)
}

func TestEnsureDevUser_PropagatesUpdateError(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	updateErr := errors.New("falha ao salvar")

	userRepo := mocks.NewMockIRepositoryUser(ctrl)
	mfaRepo := mocks.NewMockIRepositoryMFA(ctrl)

	userRepo.EXPECT().GetByMail("root@root.com").
		Return(&entity.EntityUser{ID: 7, Email: "root@root.com"}, nil)
	userRepo.EXPECT().UpdateUser(gomock.Any()).Return(updateErr)

	err := ensureDevUser(userRepo, mfaRepo, "Root", "root@root.com", "root")

	assert.ErrorIs(t, err, updateErr)
}

func TestEnsureDevUser_PropagatesResetError(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	resetErr := errors.New("falha ao resetar MFA")

	userRepo := mocks.NewMockIRepositoryUser(ctrl)
	mfaRepo := mocks.NewMockIRepositoryMFA(ctrl)

	userRepo.EXPECT().GetByMail("root@root.com").
		Return(&entity.EntityUser{ID: 7, Email: "root@root.com"}, nil)
	userRepo.EXPECT().UpdateUser(gomock.Any()).Return(nil)
	mfaRepo.EXPECT().ResetUserMFA(7).Return(resetErr)

	err := ensureDevUser(userRepo, mfaRepo, "Root", "root@root.com", "root")

	assert.ErrorIs(t, err, resetErr)
}
