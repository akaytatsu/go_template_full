package bootstrap_test

import (
	"app/config"
	"app/entity"
	"app/infrastructure/bootstrap"
	"app/mocks"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"gorm.io/gorm"
)

func TestEnsureDefaultAdmin_SkipsWhenCredentialsMissing(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	// Sem credenciais o repositório não é consultado.
	repo := mocks.NewMockIRepositoryUser(ctrl)

	assert.NoError(t, bootstrap.EnsureDefaultAdmin(repo, config.EnvironmentVars{}))
}

func TestEnsureDefaultAdmin_DoesNotTouchExistingUser(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryUser(ctrl)
	repo.EXPECT().GetByMail("admin@example.com").
		Return(&entity.EntityUser{ID: 3, Email: "admin@example.com", IsAdmin: false}, nil)

	// Nenhum CreateUser é esperado: o seed é idempotente e não reseta nada.
	err := bootstrap.EnsureDefaultAdmin(repo, config.EnvironmentVars{
		DEFAULT_ADMIN_MAIL:     "admin@example.com",
		DEFAULT_ADMIN_PASSWORD: "senha-forte-123",
	})

	assert.NoError(t, err)
}

func TestEnsureDefaultAdmin_CreatesAdmin(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	var created *entity.EntityUser

	repo := mocks.NewMockIRepositoryUser(ctrl)
	repo.EXPECT().GetByMail("admin@example.com").Return(nil, gorm.ErrRecordNotFound)
	repo.EXPECT().CreateUser(gomock.Any()).
		DoAndReturn(func(user *entity.EntityUser) error {
			created = user
			return nil
		})

	err := bootstrap.EnsureDefaultAdmin(repo, config.EnvironmentVars{
		DEFAULT_ADMIN_MAIL:     "admin@example.com",
		DEFAULT_ADMIN_PASSWORD: "senha-forte-123",
	})
	require.NoError(t, err)
	require.NotNil(t, created)

	assert.Equal(t, "admin@example.com", created.Email)
	assert.Equal(t, "Administrator", created.Name)
	assert.True(t, created.IsAdmin)
	assert.True(t, created.Active)

	// A senha vai para o banco hasheada e precisa autenticar.
	assert.NotEqual(t, "senha-forte-123", created.Password)
	assert.NoError(t, created.ValidatePassword("senha-forte-123"))
}

func TestEnsureDefaultAdmin_UsesConfiguredName(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	var created *entity.EntityUser

	repo := mocks.NewMockIRepositoryUser(ctrl)
	repo.EXPECT().GetByMail("admin@example.com").Return(nil, gorm.ErrRecordNotFound)
	repo.EXPECT().CreateUser(gomock.Any()).
		DoAndReturn(func(user *entity.EntityUser) error {
			created = user
			return nil
		})

	err := bootstrap.EnsureDefaultAdmin(repo, config.EnvironmentVars{
		DefaultAdminName:       "Dona Administradora",
		DEFAULT_ADMIN_MAIL:     "admin@example.com",
		DEFAULT_ADMIN_PASSWORD: "senha-forte-123",
	})
	require.NoError(t, err)
	require.NotNil(t, created)

	assert.Equal(t, "Dona Administradora", created.Name)
}

func TestEnsureDefaultAdmin_PropagatesRepositoryError(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryUser(ctrl)
	repo.EXPECT().GetByMail("admin@example.com").Return(nil, errors.New("db indisponível"))

	err := bootstrap.EnsureDefaultAdmin(repo, config.EnvironmentVars{
		DEFAULT_ADMIN_MAIL:     "admin@example.com",
		DEFAULT_ADMIN_PASSWORD: "senha-forte-123",
	})

	assert.EqualError(t, err, "db indisponível")
}

// Senha inválida (curta) deve abortar antes de chegar ao banco.
func TestEnsureDefaultAdmin_RejectsInvalidPassword(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	repo := mocks.NewMockIRepositoryUser(ctrl)
	repo.EXPECT().GetByMail("admin@example.com").Return(nil, gorm.ErrRecordNotFound)

	err := bootstrap.EnsureDefaultAdmin(repo, config.EnvironmentVars{
		DEFAULT_ADMIN_MAIL:     "admin@example.com",
		DEFAULT_ADMIN_PASSWORD: "curta",
	})

	assert.Error(t, err)
}
