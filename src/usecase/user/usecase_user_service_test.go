package usecase_user_test

import (
	"app/config"
	"app/entity"
	"app/mocks"
	"errors"
	"testing"

	usecase_user "app/usecase/user"

	. "github.com/smartystreets/goconvey/convey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"gorm.io/gorm"
)

func TestUsecaseUser_LoginUser(t *testing.T) {
	ctrl := gomock.NewController(t)

	defer ctrl.Finish()

	password, err := entity.GeneratePassword("password33")
	require.NoError(t, err)

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByMail(gomock.Any()).Return(&entity.EntityUser{
		Email:    "mailer@mailer.com",
		Password: password,
		Active:   true,
	}, nil)

	_, err = usecase_user.NewService(mockUserRepo).LoginUser("mailer@mailer.com", "password33")

	assert.NoError(t, err)
}

// Regressão: a flag Active existia mas nunca era checada, então uma conta
// desativada continuava autenticando.
func TestUsecaseUser_LoginUserRejectsInactive(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	password, err := entity.GeneratePassword("password33")
	require.NoError(t, err)

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByMail(gomock.Any()).Return(&entity.EntityUser{
		Email:    "mailer@mailer.com",
		Password: password,
		Active:   false,
	}, nil)

	user, err := usecase_user.NewService(mockUserRepo).LoginUser("mailer@mailer.com", "password33")

	require.ErrorIs(t, err, entity.ErrInvalidCredentials)
	assert.Nil(t, user)
}

// Sem senha temporária, uma conta pendente não tem senha utilizável.
func TestUsecaseUser_LoginUserRejectsPendingWithoutTempPassword(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	password, err := entity.GeneratePassword("password33")
	require.NoError(t, err)

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByMail(gomock.Any()).Return(&entity.EntityUser{
		Email:             "mailer@mailer.com",
		Password:          password,
		Active:            true,
		ActivationPending: true,
	}, nil)

	user, err := usecase_user.NewService(mockUserRepo).LoginUser("mailer@mailer.com", "password33")

	require.ErrorIs(t, err, entity.ErrInvalidCredentials)
	assert.Nil(t, user)
}

// Com a senha temporária do admin, o login é permitido e o handler força a
// troca antes do MFA.
func TestUsecaseUser_LoginUserAllowsPendingWithTempPassword(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	password, err := entity.GeneratePassword("temp-123456")
	require.NoError(t, err)

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByMail(gomock.Any()).Return(&entity.EntityUser{
		Email:              "mailer@mailer.com",
		Password:           password,
		Active:             true,
		ActivationPending:  true,
		MustChangePassword: true,
	}, nil)

	user, err := usecase_user.NewService(mockUserRepo).LoginUser("mailer@mailer.com", "temp-123456")

	require.NoError(t, err)
	require.NotNil(t, user)
	assert.True(t, user.MustChangePassword)
}

// Enumeração de contas: e-mail inexistente vira o mesmo erro de credencial
// inválida usado para senha errada.
func TestUsecaseUser_LoginUserUnknownEmailIsInvalidCredentials(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByMail("nao@existe.com").Return(nil, gorm.ErrRecordNotFound)

	user, err := usecase_user.NewService(mockUserRepo).LoginUser("nao@existe.com", "errada")

	require.ErrorIs(t, err, entity.ErrInvalidCredentials)
	assert.Nil(t, user)
}

func TestUsecaseUser_LoginUserWrongPasswordIsInvalidCredentials(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	password, err := entity.GeneratePassword("password33")
	require.NoError(t, err)

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByMail("mailer@mailer.com").Return(&entity.EntityUser{
		Email:    "mailer@mailer.com",
		Password: password,
		Active:   true,
	}, nil)

	user, err := usecase_user.NewService(mockUserRepo).LoginUser("mailer@mailer.com", "errada")

	require.ErrorIs(t, err, entity.ErrInvalidCredentials)
	assert.Nil(t, user)
}

func TestUsecaseUser_CreateUser(t *testing.T) {
	ctrl := gomock.NewController(t)

	defer ctrl.Finish()

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().CreateUser(gomock.Any()).Return(nil)

	Convey("User can't be created", t, func() {
		err := usecase_user.NewService(mockUserRepo).Create(&entity.EntityUser{})

		So(err, ShouldNotBeNil)
	})

	Convey("User can be created", t, func() {
		err := usecase_user.NewService(mockUserRepo).Create(&entity.EntityUser{
			Email:    "mailer@mailer.com",
			Name:     "Name",
			Password: "password33",
		})

		So(err, ShouldBeNil)
	})
}

// Create hasheia a senha exatamente uma vez, então ela precisa autenticar.
func TestUsecaseUser_CreateHashesPasswordOnce(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	var persisted *entity.EntityUser

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().CreateUser(gomock.Any()).
		DoAndReturn(func(u *entity.EntityUser) error {
			persisted = u
			return nil
		})

	err := usecase_user.NewService(mockUserRepo).Create(&entity.EntityUser{
		Name:     "Name",
		Email:    "mailer@mailer.com",
		Password: "password33",
	})
	require.NoError(t, err)
	require.NotNil(t, persisted)

	assert.NotEqual(t, "password33", persisted.Password)
	assert.NoError(t, persisted.ValidatePassword("password33"))
}

// Regressão do bug mais grave: UpdatePassword aplicava bcrypt duas vezes
// (UpdatePassword + GetValidated), então a senha nova nunca autenticava.
func TestUsecaseUser_UpdatePasswordAuthenticatesWithNewPassword(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	oldHash, err := entity.GeneratePassword("senhaAntiga1")
	require.NoError(t, err)

	stored := &entity.EntityUser{
		ID:       1,
		Name:     "Name",
		Email:    "mailer@mailer.com",
		Password: oldHash,
	}

	var persisted *entity.EntityUser

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByID(1).Return(stored, nil)
	mockUserRepo.EXPECT().UpdateUser(gomock.Any()).
		DoAndReturn(func(u *entity.EntityUser) error {
			persisted = u
			return nil
		})

	err = usecase_user.NewService(mockUserRepo).
		UpdatePassword(1, "senhaAntiga1", "senhaNova123", "senhaNova123")
	require.NoError(t, err)
	require.NotNil(t, persisted)

	require.NoError(t, persisted.ValidatePassword("senhaNova123"),
		"a senha nova tem de autenticar — bcrypt aplicado uma única vez")
	assert.Error(t, persisted.ValidatePassword("senhaAntiga1"))
}

func TestUsecaseUser_UpdatePasswordValidations(t *testing.T) {
	oldHash, err := entity.GeneratePassword("senhaAntiga1")
	require.NoError(t, err)

	cases := map[string]struct {
		old, new, confirm string
	}{
		"senha antiga errada":   {"errada", "senhaNova123", "senhaNova123"},
		"confirmacao diferente": {"senhaAntiga1", "senhaNova123", "outraCoisa12"},
		"senha nova curta":      {"senhaAntiga1", "abc", "abc"},
		"senha nova vazia":      {"senhaAntiga1", "", ""},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
			mockUserRepo.EXPECT().GetByID(1).Return(&entity.EntityUser{
				ID:       1,
				Name:     "Name",
				Email:    "mailer@mailer.com",
				Password: oldHash,
			}, nil)
			// Nenhum destes casos deve chegar a persistir.

			err := usecase_user.NewService(mockUserRepo).
				UpdatePassword(1, tc.old, tc.new, tc.confirm)

			assert.Error(t, err)
		})
	}
}

// Update usa Save (grava todas as colunas). Payload sem senha deve preservar o
// hash atual em vez de zerá-lo.
func TestUsecaseUser_UpdatePreservesPasswordWhenAbsent(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	existingHash, err := entity.GeneratePassword("senhaAtual12")
	require.NoError(t, err)

	var persisted *entity.EntityUser

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByID(1).Return(&entity.EntityUser{ID: 1, Password: existingHash}, nil)
	mockUserRepo.EXPECT().UpdateUser(gomock.Any()).
		DoAndReturn(func(u *entity.EntityUser) error {
			persisted = u
			return nil
		})

	err = usecase_user.NewService(mockUserRepo).Update(&entity.EntityUser{
		ID:    1,
		Name:  "Novo Nome",
		Email: "novo@example.com",
	})
	require.NoError(t, err)
	require.NotNil(t, persisted)

	assert.Equal(t, existingHash, persisted.Password)
	assert.NoError(t, persisted.ValidatePassword("senhaAtual12"))
}

// Payload com senha: precisa ser hasheada, nunca gravada em texto puro.
func TestUsecaseUser_UpdateHashesProvidedPassword(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	var persisted *entity.EntityUser

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByID(1).Return(&entity.EntityUser{ID: 1, Password: "hash-antigo"}, nil)
	mockUserRepo.EXPECT().UpdateUser(gomock.Any()).
		DoAndReturn(func(u *entity.EntityUser) error {
			persisted = u
			return nil
		})

	err := usecase_user.NewService(mockUserRepo).Update(&entity.EntityUser{
		ID:       1,
		Name:     "Nome",
		Email:    "novo@example.com",
		Password: "senhaNova123",
	})
	require.NoError(t, err)
	require.NotNil(t, persisted)

	assert.NotEqual(t, "senhaNova123", persisted.Password, "senha não pode ir em texto puro para o banco")
	assert.NoError(t, persisted.ValidatePassword("senhaNova123"))
}

// Mass assignment: mesmo que um EntityUser chegue com IsAdmin=true, o update
// mantém o privilégio atual do registro.
func TestUsecaseUser_UpdatePreservesCurrentIsAdmin(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	var persisted *entity.EntityUser

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByID(1).Return(&entity.EntityUser{
		ID:       1,
		Password: "hash-atual",
		IsAdmin:  false,
	}, nil)
	mockUserRepo.EXPECT().UpdateUser(gomock.Any()).
		DoAndReturn(func(u *entity.EntityUser) error {
			persisted = u
			return nil
		})

	err := usecase_user.NewService(mockUserRepo).Update(&entity.EntityUser{
		ID:      1,
		Name:    "Nome",
		Email:   "novo@example.com",
		IsAdmin: true,
	})
	require.NoError(t, err)
	require.NotNil(t, persisted)

	assert.False(t, persisted.IsAdmin, "update não pode promover o usuário")
}

func TestUsecaseUser_GetUserByTokenRejectsInactive(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	config.EnvironmentVariables.JWT_SECRET_KEY = "chave-de-teste"

	userWithToken := entity.EntityUser{ID: 1}

	token, err := userWithToken.JWTTokenGenerator()
	require.NoError(t, err)

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByID(1).Return(&entity.EntityUser{ID: 1, Active: false}, nil)

	user, err := usecase_user.NewService(mockUserRepo).GetUserByToken(token)

	require.ErrorIs(t, err, entity.ErrInactiveUser)
	assert.Nil(t, user)
}

func TestUsecaseUser_GetUserByTokenAllowsActive(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	config.EnvironmentVariables.JWT_SECRET_KEY = "chave-de-teste"

	userWithToken := entity.EntityUser{ID: 1}

	token, err := userWithToken.JWTTokenGenerator()
	require.NoError(t, err)

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByID(1).Return(&entity.EntityUser{ID: 1, Active: true}, nil)

	user, err := usecase_user.NewService(mockUserRepo).GetUserByToken(token)

	require.NoError(t, err)
	require.NotNil(t, user)
	assert.Equal(t, 1, user.ID)
}

func TestUsecaseUser_GetUserByTokenPropagatesRepoError(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	// Token inválido: o repositório não deve nem ser consultado.
	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)

	user, err := usecase_user.NewService(mockUserRepo).GetUserByToken("token-invalido")

	require.Error(t, err)
	assert.Nil(t, user)
}

func TestUsecaseUser_GetUsersPropagatesTotal(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetUsers(gomock.Any()).
		Return([]entity.EntityUser{{ID: 1}}, int64(42), nil)

	users, total, err := usecase_user.NewService(mockUserRepo).
		GetUsers(entity.EntityUserFilters{Page: 0, PageSize: 10})

	require.NoError(t, err)
	assert.Len(t, users, 1)
	assert.Equal(t, int64(42), total)
}

func TestUsecaseUser_GetUserStatsDelegatesToRepository(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	want := entity.EntityUserStats{Total: 8, Active: 6, Inactive: 2, WithoutMFA: 1}

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetUserStats().Return(want, nil)

	got, err := usecase_user.NewService(mockUserRepo).GetUserStats()

	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestUsecaseUser_LoginUserPropagatesRepoError(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByMail("nao@existe.com").Return(nil, errors.New("record not found"))

	user, err := usecase_user.NewService(mockUserRepo).LoginUser("nao@existe.com", "qualquer")

	require.Error(t, err)
	assert.Nil(t, user)
}

// Um reset de MFA incrementa o epoch no banco; o token emitido antes deixa de
// valer mesmo com assinatura correta.
func TestUsecaseUser_GetUserByTokenRejectsStaleMFAEpoch(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	config.EnvironmentVariables.JWT_SECRET_KEY = "chave-de-teste"

	stale := entity.EntityUser{ID: 1, MFAEpoch: 2, MFAVerified: true}

	token, err := stale.JWTTokenGenerator()
	require.NoError(t, err)

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByID(1).Return(&entity.EntityUser{ID: 1, Active: true, MFAEpoch: 3}, nil)

	user, err := usecase_user.NewService(mockUserRepo).GetUserByToken(token)

	require.ErrorIs(t, err, entity.ErrInvalidToken)
	assert.Nil(t, user)
}

func TestUsecaseUser_GetUserByTokenPropagatesMFAVerified(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	config.EnvironmentVariables.JWT_SECRET_KEY = "chave-de-teste"

	stored := entity.EntityUser{ID: 1, Active: true, MFAEpoch: 5, MFAVerified: true}

	token, err := stored.JWTTokenGenerator()
	require.NoError(t, err)

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByID(1).Return(&entity.EntityUser{ID: 1, Active: true, MFAEpoch: 5}, nil)

	user, err := usecase_user.NewService(mockUserRepo).GetUserByToken(token)

	require.NoError(t, err)
	require.NotNil(t, user)
	assert.True(t, user.MFAVerified)
}

// Update usa Save: precisa preservar o MFAEpoch atual para não reverter uma
// revogação feita por reset concorrente.
func TestUsecaseUser_UpdatePreservesMFAEpoch(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	var persisted *entity.EntityUser

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByID(1).Return(&entity.EntityUser{
		ID:       1,
		Password: "hash-atual",
		MFAEpoch: 9,
	}, nil)
	mockUserRepo.EXPECT().UpdateUser(gomock.Any()).
		DoAndReturn(func(u *entity.EntityUser) error {
			persisted = u
			return nil
		})

	err := usecase_user.NewService(mockUserRepo).Update(&entity.EntityUser{
		ID:       1,
		Name:     "Nome",
		Email:    "novo@example.com",
		MFAEpoch: 0,
	})
	require.NoError(t, err)
	require.NotNil(t, persisted)

	assert.Equal(t, 9, persisted.MFAEpoch)
}

func TestUsecaseUser_AdminUpdateChangesRoleAndStatus(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	current := &entity.EntityUser{
		ID:       1,
		Name:     "Antigo",
		Email:    "antigo@example.com",
		Password: "hash-atual",
		MFAEpoch: 4,
		IsAdmin:  false,
		Active:   true,
	}

	var persisted *entity.EntityUser

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByID(1).Return(current, nil)
	mockUserRepo.EXPECT().UpdateUser(gomock.Any()).
		DoAndReturn(func(user *entity.EntityUser) error {
			persisted = user
			return nil
		})

	err := usecase_user.NewService(mockUserRepo).
		AdminUpdate(1, "  Novo Nome  ", "novo@example.com", true, false)
	require.NoError(t, err)
	require.NotNil(t, persisted)

	assert.Equal(t, "Novo Nome", persisted.Name)
	assert.Equal(t, "novo@example.com", persisted.Email)
	assert.True(t, persisted.IsAdmin)
	assert.False(t, persisted.Active)
	assert.Equal(t, "hash-atual", persisted.Password, "a senha não muda na edição")
	assert.Equal(t, 4, persisted.MFAEpoch, "o epoch não muda na edição")
}

func TestUsecaseUser_AdminUpdateRejectsInvalidEmail(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByID(1).Return(&entity.EntityUser{
		ID:       1,
		Password: "hash-atual",
	}, nil)

	err := usecase_user.NewService(mockUserRepo).
		AdminUpdate(1, "Nome Válido", "email-invalido", false, true)

	require.Error(t, err)
}

func TestUsecaseUser_GenerateTemporaryPasswordHashesAndRevokes(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	current := &entity.EntityUser{
		ID:       1,
		Password: "hash-antigo",
		MFAEpoch: 3,
	}

	var persisted *entity.EntityUser

	mockUserRepo := mocks.NewMockIRepositoryUser(ctrl)
	mockUserRepo.EXPECT().GetByID(1).Return(current, nil)
	mockUserRepo.EXPECT().UpdateUser(gomock.Any()).
		DoAndReturn(func(user *entity.EntityUser) error {
			persisted = user
			return nil
		})

	password, err := usecase_user.NewService(mockUserRepo).GenerateTemporaryPassword(1)
	require.NoError(t, err)
	require.NotNil(t, persisted)

	assert.Len(t, password, 16)
	assert.NotEqual(t, password, persisted.Password, "o texto puro não pode ser gravado")
	require.NoError(t, persisted.ValidatePassword(password))
	assert.Equal(t, 4, persisted.MFAEpoch, "a troca de senha revoga sessões antigas")
	assert.True(t, persisted.MustChangePassword, "o primeiro login precisa trocar a senha temporária")
}
