// Comando devuser garante o usuário de desenvolvimento root@root.com com a
// senha "root", ativo e administrador, e reseta o MFA dele.
//
// É um binário separado do servidor: o Dockerfile de produção compila apenas o
// pacote raiz, então este comando não entra na imagem final. Além disso, ele
// recusa execução quando config.IsProduction() é verdadeiro.
package main

import (
	"app/config"
	"app/entity"
	"app/infrastructure/postgres"
	"app/infrastructure/repository"
	"errors"
	"fmt"
	"log"
	"os"

	"gorm.io/gorm"
)

const (
	devUserName     = "Root"
	devUserEmail    = "root@root.com"
	devUserPassword = "root"
)

// userRepository e mfaResetter são as interfaces mínimas usadas pelo comando.
// Tanto os repositórios reais quanto os mocks gerados as satisfazem.
type userRepository interface {
	GetByMail(email string) (*entity.EntityUser, error)
	CreateUser(user *entity.EntityUser) error
	UpdateUser(user *entity.EntityUser) error
}

type mfaResetter interface {
	ResetUserMFA(userID int) error
}

func main() {
	if err := run(); err != nil {
		log.Printf("devuser: %v", err)
		os.Exit(1)
	}
}

func run() error {
	config.ReadEnvironmentVars()

	// O guardrail vem antes de qualquer acesso ao banco: Connect() entra em
	// panic se a conexão falhar.
	if config.IsProduction() {
		return errors.New("recusando executar em produção (ENV=prod/IS_RELEASE=true)")
	}

	conn := postgres.Connect()
	if err := postgres.Migrations(); err != nil {
		return fmt.Errorf("migrations: %w", err)
	}

	if err := ensureDevUser(
		repository.NewUserPostgres(conn),
		repository.NewMFAPostgres(conn),
		devUserName,
		devUserEmail,
		devUserPassword,
	); err != nil {
		return err
	}

	log.Printf("usuário de desenvolvimento pronto: email=%s senha=%s admin=true ativo=true mfa=resetado",
		devUserEmail, devUserPassword)
	log.Println("sessões antigas foram invalidadas pelo reset de MFA: faça login novamente")

	return nil
}

// ensureDevUser cria o usuário quando ele não existe e, quando já existe,
// garante nome, senha, privilégio e status. Em ambos os casos o MFA é resetado
// por último.
func ensureDevUser(
	repo userRepository,
	mfaRepo mfaResetter,
	name, email, password string,
) error {
	// GeneratePassword é usado de propósito no lugar de NewUser/GetValidated/
	// UpdatePassword: a senha de desenvolvimento "root" tem menos de 8
	// caracteres e seria rejeitada pela validação do domínio. O bcrypt é
	// aplicado exatamente uma vez.
	hash, err := entity.GeneratePassword(password)
	if err != nil {
		return fmt.Errorf("gerar hash da senha: %w", err)
	}

	user, err := repo.GetByMail(email)

	switch {
	case errors.Is(err, gorm.ErrRecordNotFound), err == nil && user == nil:
		user = &entity.EntityUser{
			Name:     name,
			Email:    email,
			Password: hash,
			IsAdmin:  true,
			Active:   true,
		}

		if err := repo.CreateUser(user); err != nil {
			return fmt.Errorf("criar usuário: %w", err)
		}
	case err != nil:
		return fmt.Errorf("buscar usuário: %w", err)
	default:
		user.Name = name
		user.Password = hash
		user.IsAdmin = true
		user.Active = true

		// Atualiza antes de resetar o MFA: UpdateUser usa Save e regravaria o
		// MFAEpoch anterior se fosse chamado depois do reset.
		if err := repo.UpdateUser(user); err != nil {
			return fmt.Errorf("atualizar usuário: %w", err)
		}
	}

	// ResetUserMFA apaga user_totp e webauthn_credentials e incrementa
	// entity_users.mfa_epoch numa transação, invalidando sessões e tokens
	// pendentes antigos.
	if err := mfaRepo.ResetUserMFA(user.ID); err != nil {
		return fmt.Errorf("resetar MFA: %w", err)
	}

	return nil
}
