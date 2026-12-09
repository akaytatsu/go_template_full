package repository

import (
	"app/entity"
	"errors"
	"time"

	"gorm.io/gorm"
)

// CreateUserActionToken grava o hash do token de ativação ou de redefinição.
func (u *RepositoryUser) CreateUserActionToken(token *entity.EntityUserActionToken) error {
	return u.DB.Create(token).Error
}

// GetUserActionTokenByHash resolve o token pelo SHA-256. O valor bruto nunca é
// persistido, então uma leitura do banco não permite reconstruir o link.
func (u *RepositoryUser) GetUserActionTokenByHash(hash string) (*entity.EntityUserActionToken, error) {
	var token entity.EntityUserActionToken

	if err := u.DB.Where("token_hash = ?", hash).First(&token).Error; err != nil {
		return nil, err
	}

	return &token, nil
}

// InvalidateUserActionTokens marca como usados todos os tokens pendentes do
// usuário. purpose vazio alcança os dois fluxos.
func (u *RepositoryUser) InvalidateUserActionTokens(userID int, purpose string) error {
	query := u.DB.Model(&entity.EntityUserActionToken{}).
		Where("user_id = ? AND used_at IS NULL", userID)

	if purpose != "" {
		query = query.Where("purpose = ?", purpose)
	}

	return query.Update("used_at", time.Now()).Error
}

// InvalidateUserActionToken queima um token específico, usado quando o envio
// do e-mail falha e não deve sobrar um link válido que ninguém recebeu.
func (u *RepositoryUser) InvalidateUserActionToken(tokenID int) error {
	return u.DB.Model(&entity.EntityUserActionToken{}).
		Where("id = ? AND used_at IS NULL", tokenID).
		Update("used_at", time.Now()).Error
}

// LastUserActionTokenAt devolve a criação do último token ainda não usado do
// propósito. Tokens já consumidos não contam para o cooldown de reenvio.
func (u *RepositoryUser) LastUserActionTokenAt(userID int, purpose string) (time.Time, error) {
	var token entity.EntityUserActionToken

	err := u.DB.
		Where("user_id = ? AND purpose = ? AND used_at IS NULL", userID, purpose).
		Order("created_at DESC").
		Take(&token).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return time.Time{}, nil
	}

	if err != nil {
		return time.Time{}, err
	}

	return token.CreatedAt, nil
}

// CompleteUserActionToken consome o token e grava o usuário na mesma
// transação. Se o UPDATE condicional não afetar uma linha (token usado,
// expirado ou inexistente), nenhum usuário é gravado e o retorno é false.
func (u *RepositoryUser) CompleteUserActionToken(tokenID int, user *entity.EntityUser, at time.Time) (bool, error) {
	completed := false

	err := u.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&entity.EntityUserActionToken{}).
			Where("id = ? AND used_at IS NULL AND expires_at > ?", tokenID, at).
			Update("used_at", at)
		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected != 1 {
			return nil
		}

		if err := tx.Save(user).Error; err != nil {
			return err
		}

		completed = true

		return nil
	})
	if err != nil {
		return false, err
	}

	return completed, nil
}
