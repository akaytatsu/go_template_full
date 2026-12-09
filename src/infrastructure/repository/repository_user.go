package repository

import (
	"app/entity"

	"gorm.io/gorm"
)

type RepositoryUser struct {
	DB *gorm.DB
}

func NewUserPostgres(db *gorm.DB) *RepositoryUser {
	return &RepositoryUser{DB: db}
}

func (u *RepositoryUser) GetByID(id int) (user *entity.EntityUser, err error) {
	err = u.DB.First(&user, id).Error

	return user, err
}

func (u *RepositoryUser) GetByMail(email string) (user *entity.EntityUser, err error) {
	err = u.DB.Where("email = ?", email).First(&user).Error

	return user, err
}

func (u *RepositoryUser) CreateUser(user *entity.EntityUser) error {
	return u.DB.Create(&user).Error
}

// UpdateUser grava o usuário inteiro. A existência é conferida pelo ID, e não
// pelo e-mail: a edição administrativa pode trocar o endereço.
func (u *RepositoryUser) UpdateUser(user *entity.EntityUser) error {
	if _, err := u.GetByID(user.ID); err != nil {
		return err
	}

	return u.DB.Save(user).Error
}

// DeleteUser apaga o usuário e os fatores de MFA na mesma transação. O
// AutoMigrate não cria cascade, então as linhas filhas precisam sair junto.
func (u *RepositoryUser) DeleteUser(user *entity.EntityUser) error {
	return u.DB.Transaction(func(tx *gorm.DB) error {
		var existing entity.EntityUser

		if err := tx.Where("email = ?", user.Email).First(&existing).Error; err != nil {
			return err
		}

		if err := tx.Where("user_id = ?", existing.ID).Delete(&entity.EntityUserTOTP{}).Error; err != nil {
			return err
		}

		if err := tx.Where("user_id = ?", existing.ID).Delete(&entity.EntityWebAuthnCredential{}).Error; err != nil {
			return err
		}

		if err := tx.Where("user_id = ?", existing.ID).Delete(&entity.EntityUserActionToken{}).Error; err != nil {
			return err
		}

		return tx.Delete(&existing).Error
	})
}

func (u *RepositoryUser) GetUsersFromIDs(ids []int) (users []entity.EntityUser, err error) {
	users = make([]entity.EntityUser, 0)

	err = u.DB.Where("id IN ?", ids).Find(&users).Error

	return users, err
}

// applyUserFilters aplica os filtros de busca sem paginação, para que a mesma
// cláusula sirva ao Count e ao Find.
func (u *RepositoryUser) applyUserFilters(filters entity.EntityUserFilters) *gorm.DB {
	query := u.DB.Model(&entity.EntityUser{})

	if filters.Search != "" {
		query = query.Where("name LIKE ? or email LIKE ?", "%"+filters.Search+"%", "%"+filters.Search+"%")
	}

	if filters.Active != nil {
		query = query.Where("active = ?", *filters.Active)
	}

	if filters.ActivationPending != nil {
		query = query.Where("activation_pending = ?", *filters.ActivationPending)
	}

	if len(filters.IDs) > 0 {
		query = query.Where("id IN ?", filters.IDs)
	}

	return query
}

func (u *RepositoryUser) GetUsers(filters entity.EntityUserFilters) (users []entity.EntityUser, total int64, err error) {
	users = make([]entity.EntityUser, 0)

	if err = u.applyUserFilters(filters).Count(&total).Error; err != nil {
		return users, 0, err
	}

	// O registro precisa de uma ordem estável: sem ORDER BY o Postgres devolve
	// a linha atualizada primeiro, e a conta recém-reativada saltaria para o
	// topo da listagem.
	query := u.applyUserFilters(filters).Order("id ASC")

	if filters.PageSize > 0 {
		query = query.Limit(filters.PageSize).Offset(filters.Page * filters.PageSize)
	}

	err = query.Find(&users).Error

	return users, total, err
}

// GetUserStats agrega a base inteira em uma consulta. A conta sem segundo fator
// é aquela ativa que não tem TOTP confirmado nem credencial WebAuthn.
func (u *RepositoryUser) GetUserStats() (entity.EntityUserStats, error) {
	var stats entity.EntityUserStats

	err := u.DB.Raw(`
		SELECT
			COUNT(*) AS total,
			COUNT(*) FILTER (WHERE u.active) AS active,
			COUNT(*) FILTER (WHERE NOT u.active) AS inactive,
			COUNT(*) FILTER (
				WHERE u.active
					AND NOT u.activation_pending
					AND NOT EXISTS (
						SELECT 1 FROM user_totp t
						WHERE t.user_id = u.id AND t.confirmed
					)
					AND NOT EXISTS (
						SELECT 1 FROM webauthn_credentials w
						WHERE w.user_id = u.id
					)
			) AS without_mfa
		FROM entity_users u
	`).Scan(&stats).Error

	return stats, err
}

func (u *RepositoryUser) GetUser(id int) (user *entity.EntityUser, err error) {
	err = u.DB.First(&user, id).Error

	return user, err
}
