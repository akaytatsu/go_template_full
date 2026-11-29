package bootstrap

import (
	"app/config"
	"app/entity"
	"errors"
	"log"
	"strings"

	usecase_user "app/usecase/user"

	"gorm.io/gorm"
)

// EnsureDefaultAdmin cria o primeiro administrador quando as credenciais
// DEFAULT_ADMIN_* estão configuradas. É idempotente: se o e-mail já existir,
// nada é alterado (em especial, a senha e o privilégio nunca são resetados).
//
// Sem API de criação de usuário, esse seed é o que torna o login utilizável num
// banco vazio.
func EnsureDefaultAdmin(repo usecase_user.IRepositoryUser, cfg config.EnvironmentVars) error {
	mail := strings.TrimSpace(cfg.DEFAULT_ADMIN_MAIL)
	password := cfg.DEFAULT_ADMIN_PASSWORD

	if mail == "" || password == "" {
		log.Println("DEFAULT_ADMIN_MAIL/DEFAULT_ADMIN_PASSWORD não definidos: seed de administrador ignorado")

		return nil
	}

	existing, err := repo.GetByMail(mail)
	if err == nil && existing != nil {
		log.Printf("administrador %q já existe (id=%d): seed ignorado", mail, existing.ID)

		return nil
	}

	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	name := strings.TrimSpace(cfg.DefaultAdminName)
	if name == "" {
		name = "Administrator"
	}

	user := &entity.EntityUser{
		Name:     name,
		Email:    mail,
		Password: password,
		IsAdmin:  true,
		Active:   true,
	}

	// GetValidated aplica o bcrypt exatamente uma vez sobre a senha em texto
	// puro. Não chamar GeneratePassword antes, nem GetValidated depois.
	if err := user.GetValidated(); err != nil {
		return err
	}

	if err := repo.CreateUser(user); err != nil {
		return err
	}

	log.Printf("administrador criado: email=%s id=%d", user.Email, user.ID)

	return nil
}
