package usecase_user

import (
	"app/entity"
	"errors"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type UseCaseUser struct {
	repo IRepositoryUser
}

// dummyPasswordHash é comparado quando o e-mail não existe (ou a conta está
// inativa), para que o tempo de resposta do login não revele se a conta existe.
// Gerado uma única vez, com o mesmo custo dos hashes reais.
var dummyPasswordHash = func() string {
	hash, err := entity.GeneratePassword("dummy-password-for-timing-only")
	if err != nil {
		panic(err)
	}

	return hash
}()

func NewService(repository IRepositoryUser) *UseCaseUser {
	return &UseCaseUser{repo: repository}
}

func (u *UseCaseUser) LoginUser(email string, password string) (*entity.EntityUser, error) {
	user, err := u.repo.GetByMail(email)
	if err != nil {
		// E-mail inexistente e senha errada precisam produzir a mesma resposta,
		// senão dá para enumerar contas pelo status do login.
		if errors.Is(err, gorm.ErrRecordNotFound) {
			compareDummyPassword(password)

			return nil, entity.ErrInvalidCredentials
		}

		return nil, err
	}

	// Conta pendente só entra com a senha temporária gerada pelo admin. Sem
	// ela, a senha aleatória descartada na criação nunca confere e a resposta
	// segue indistinguível de credencial inválida.
	if user == nil || !user.Active || (user.ActivationPending && !user.MustChangePassword) {
		compareDummyPassword(password)

		return nil, entity.ErrInvalidCredentials
	}

	err = user.ValidatePassword(password)
	if err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return nil, entity.ErrInvalidCredentials
		}

		return nil, err
	}

	return user, nil
}

// compareDummyPassword executa um bcrypt com o mesmo custo de uma verificação
// real. O resultado é descartado de propósito; o objetivo é igualar o tempo.
func compareDummyPassword(password string) {
	dummy := entity.EntityUser{Password: dummyPasswordHash}
	//nolint:errcheck // resultado descartado de propósito para igualar o tempo de resposta
	_ = dummy.ValidatePassword(password)
}

func (u *UseCaseUser) Create(user *entity.EntityUser) error {
	if err := user.GetValidated(); err != nil {
		return err
	}

	return u.repo.CreateUser(user)
}

// Update persiste o usuário. O repositório usa Save (grava todas as colunas),
// então a senha precisa de tratamento explícito: vinda em texto puro no payload
// ela seria gravada sem hash. Payload sem senha preserva o hash atual.
func (u *UseCaseUser) Update(user *entity.EntityUser) error {
	current, err := u.repo.GetByID(user.ID)
	if err != nil {
		return err
	}

	if current == nil {
		return gorm.ErrRecordNotFound
	}

	// IsAdmin não é editável pelo update. Preservar o valor atual também evita
	// que o Save zere o privilégio de um administrador.
	user.IsAdmin = current.IsAdmin

	// MFAEpoch só muda no reset de MFA. Como o repositório usa Save, preservar
	// o valor atual evita reverter uma revogação concorrente.
	user.MFAEpoch = current.MFAEpoch

	if user.Password == "" {
		user.Password = current.Password
	} else if err := user.UpdatePassword(user.Password); err != nil {
		return err
	}

	return u.repo.UpdateUser(user)
}

// AdminUpdate aplica a edição feita por um administrador. Diferente de Update,
// permite alterar papel e status. A proteção para não remover o próprio acesso
// fica no handler, que é quem conhece o administrador da requisição.
func (u *UseCaseUser) AdminUpdate(id int, name, email string, isAdmin, active bool) error {
	current, err := u.repo.GetByID(id)
	if err != nil {
		return err
	}

	if current == nil {
		return gorm.ErrRecordNotFound
	}

	updated := *current
	updated.Name = strings.TrimSpace(name)
	updated.Email = strings.TrimSpace(email)
	updated.IsAdmin = isAdmin
	updated.Active = active

	if err := updated.Validate(); err != nil {
		return err
	}

	return u.repo.UpdateUser(&updated)
}

func (u *UseCaseUser) Delete(user *entity.EntityUser) error {
	return u.repo.DeleteUser(user)
}

// GenerateTemporaryPassword troca a senha do usuário por uma senha aleatória e
// incrementa o MFAEpoch, revogando sessões e tokens pendentes emitidos antes.
// O hash é gravado; o texto puro só existe na resposta exibida ao administrador.
func (u *UseCaseUser) GenerateTemporaryPassword(id int) (string, error) {
	user, err := u.repo.GetByID(id)
	if err != nil {
		return "", err
	}

	if user == nil {
		return "", gorm.ErrRecordNotFound
	}

	password, err := entity.NewTemporaryPassword()
	if err != nil {
		return "", err
	}

	if err := user.UpdatePassword(password); err != nil {
		return "", err
	}

	// A senha é conhecida pelo admin; o primeiro login com ela precisa passar
	// pela troca obrigatória antes do MFA.
	user.MustChangePassword = true
	user.MFAEpoch++

	if err := u.repo.UpdateUser(user); err != nil {
		return "", err
	}

	return password, nil
}

func (u *UseCaseUser) GetUserByToken(token string) (*entity.EntityUser, error) {
	claims, err := (&entity.EntityUser{}).ValidateToken(token)
	if err != nil {
		return nil, err
	}

	user, err := u.repo.GetByID(claims.ID)
	if err != nil {
		return nil, err
	}

	if user == nil {
		return nil, gorm.ErrRecordNotFound
	}

	if !user.Active || user.ActivationPending {
		return nil, entity.ErrInactiveUser
	}

	// Um reset de MFA incrementa o epoch no banco; tokens emitidos antes (de
	// sessão ou pendentes) deixam de valer sem store server-side.
	if claims.MFAEpoch != user.MFAEpoch {
		return nil, entity.ErrInvalidToken
	}

	user.MFAVerified = claims.MFAVerified

	return user, nil
}

func (u *UseCaseUser) UpdatePassword(id int, oldPassword, newPassword, confirmPassword string) error {
	user, err := u.repo.GetByID(id)
	if err != nil {
		return err
	}

	err = user.ValidatePassword(oldPassword)
	if err != nil {
		return err
	}

	if newPassword != confirmPassword {
		return errors.New("passwords do not match")
	}

	// UpdatePassword já valida a senha em texto puro e aplica o bcrypt. Chamar
	// GetValidated aqui hashearia o hash e a senha nova nunca autenticaria.
	if err := user.UpdatePassword(newPassword); err != nil {
		return err
	}

	return u.repo.UpdateUser(user)
}

func (u *UseCaseUser) GetUsersFromIDs(ids []int) (users []entity.EntityUser, err error) {
	return u.repo.GetUsersFromIDs(ids)
}

func (u *UseCaseUser) GetUsers(filters entity.EntityUserFilters) (users []entity.EntityUser, total int64, err error) {
	return u.repo.GetUsers(filters)
}

func (u *UseCaseUser) GetUser(id int) (user *entity.EntityUser, err error) {
	return u.repo.GetUser(id)
}

func (u *UseCaseUser) GetUserStats() (entity.EntityUserStats, error) {
	return u.repo.GetUserStats()
}

func JWTTokenGenerator(u entity.EntityUser) (string, error) {
	return u.JWTTokenGenerator()
}
