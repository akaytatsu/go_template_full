package repository

import (
	"app/entity"
	"errors"
	"time"

	"gorm.io/gorm"
)

// RepositoryMFA persiste fatores TOTP e credenciais WebAuthn.
type RepositoryMFA struct {
	DB *gorm.DB
}

func NewMFAPostgres(db *gorm.DB) *RepositoryMFA {
	return &RepositoryMFA{DB: db}
}

// GetTOTP devolve nil, nil quando o usuário ainda não tem segredo.
func (r *RepositoryMFA) GetTOTP(userID int) (*entity.EntityUserTOTP, error) {
	var row entity.EntityUserTOTP

	err := r.DB.Where("user_id = ?", userID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return &row, nil
}

// UpsertPendingTOTP cria ou substitui apenas um segredo não confirmado. Um
// TOTP confirmado nunca é sobrescrito.
func (r *RepositoryMFA) UpsertPendingTOTP(userID int, cipher []byte) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row entity.EntityUserTOTP

		err := tx.Where("user_id = ?", userID).First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Create(&entity.EntityUserTOTP{
				UserID:       userID,
				SecretCipher: cipher,
			}).Error
		}

		if err != nil {
			return err
		}

		if row.Confirmed {
			return entity.ErrTOTPAlreadyConfirmed
		}

		return tx.Model(&entity.EntityUserTOTP{}).
			Where("user_id = ? AND confirmed = ?", userID, false).
			Updates(map[string]any{
				"secret_cipher":     cipher,
				"last_used_counter": 0,
				"updated_at":        time.Now(),
			}).Error
	})
}

// ConfirmTOTP ativa o TOTP e avança o contador de forma atômica. Serve tanto
// para a confirmação inicial quanto para cada verificação posterior: o WHERE
// exige confirmed=false ou last_used_counter menor que o contador novo.
func (r *RepositoryMFA) ConfirmTOTP(userID int, counter int64) (bool, error) {
	result := r.DB.Model(&entity.EntityUserTOTP{}).
		Where("user_id = ? AND (confirmed = ? OR last_used_counter < ?)", userID, false, counter).
		Updates(map[string]any{
			"confirmed":         true,
			"last_used_counter": counter,
			"updated_at":        time.Now(),
		})

	return result.RowsAffected == 1, result.Error
}

func (r *RepositoryMFA) DeleteTOTP(userID int) error {
	return r.DB.Where("user_id = ?", userID).Delete(&entity.EntityUserTOTP{}).Error
}

func (r *RepositoryMFA) ListCredentials(userID int) ([]entity.EntityWebAuthnCredential, error) {
	rows := make([]entity.EntityWebAuthnCredential, 0)

	err := r.DB.Where("user_id = ?", userID).Order("id ASC").Find(&rows).Error

	return rows, err
}

// GetCredentialByCredentialID devolve nil, nil quando não encontra.
func (r *RepositoryMFA) GetCredentialByCredentialID(credID []byte) (*entity.EntityWebAuthnCredential, error) {
	var row entity.EntityWebAuthnCredential

	err := r.DB.Where("credential_id = ?", credID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return &row, nil
}

func (r *RepositoryMFA) CreateCredential(row *entity.EntityWebAuthnCredential) error {
	return r.DB.Create(row).Error
}

// UpdateCredentialAfterAssertion atualiza a credencial apenas se o sign count
// ainda for o esperado. RowsAffected==0 indica replay ou corrida.
func (r *RepositoryMFA) UpdateCredentialAfterAssertion(
	credID []byte,
	expectedSignCount uint32,
	jsonBlob []byte,
	newSignCount uint32,
) (bool, error) {
	result := r.DB.Model(&entity.EntityWebAuthnCredential{}).
		Where("credential_id = ? AND sign_count = ?", credID, expectedSignCount).
		Updates(map[string]any{
			"credential_json": jsonBlob,
			"sign_count":      newSignCount,
			"updated_at":      time.Now(),
		})

	return result.RowsAffected == 1, result.Error
}

func (r *RepositoryMFA) GetStatus(userID int) (entity.MFAStatus, error) {
	status := entity.MFAStatus{}

	var totp entity.EntityUserTOTP

	err := r.DB.Where("user_id = ? AND confirmed = ?", userID, true).First(&totp).Error
	switch {
	case err == nil:
		status.TOTPConfirmed = true
	case errors.Is(err, gorm.ErrRecordNotFound):
		// sem TOTP confirmado
	default:
		return entity.MFAStatus{}, err
	}

	if err := r.DB.Model(&entity.EntityWebAuthnCredential{}).
		Where("user_id = ?", userID).
		Count(&status.WebAuthnCount).Error; err != nil {
		return entity.MFAStatus{}, err
	}

	return status, nil
}

func (r *RepositoryMFA) MFAConfirmed(userID int) (bool, error) {
	status, err := r.GetStatus(userID)
	if err != nil {
		return false, err
	}

	return status.Confirmed(), nil
}

// MFAStatuses resolve o status de vários usuários em duas consultas agrupadas.
func (r *RepositoryMFA) MFAStatuses(userIDs []int) (map[int]entity.MFAStatus, error) {
	statuses := make(map[int]entity.MFAStatus, len(userIDs))

	if len(userIDs) == 0 {
		return statuses, nil
	}

	for _, id := range userIDs {
		statuses[id] = entity.MFAStatus{}
	}

	var totpRows []struct {
		UserID int
	}

	if err := r.DB.Model(&entity.EntityUserTOTP{}).
		Select("user_id").
		Where("user_id IN ? AND confirmed = ?", userIDs, true).
		Scan(&totpRows).Error; err != nil {
		return nil, err
	}

	for _, row := range totpRows {
		status := statuses[row.UserID]
		status.TOTPConfirmed = true
		statuses[row.UserID] = status
	}

	var countRows []struct {
		UserID int
		Total  int64
	}

	if err := r.DB.Model(&entity.EntityWebAuthnCredential{}).
		Select("user_id, COUNT(*) AS total").
		Where("user_id IN ?", userIDs).
		Group("user_id").
		Scan(&countRows).Error; err != nil {
		return nil, err
	}

	for _, row := range countRows {
		status := statuses[row.UserID]
		status.WebAuthnCount = row.Total
		statuses[row.UserID] = status
	}

	return statuses, nil
}

// ResetUserMFA apaga os fatores e incrementa o MFAEpoch na mesma transação. O
// incremento revoga sessões e tokens pendentes anteriores.
func (r *RepositoryMFA) ResetUserMFA(userID int) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&entity.EntityUserTOTP{}).Error; err != nil {
			return err
		}

		if err := tx.Where("user_id = ?", userID).Delete(&entity.EntityWebAuthnCredential{}).Error; err != nil {
			return err
		}

		result := tx.Model(&entity.EntityUser{}).
			Where("id = ?", userID).
			UpdateColumn("mfa_epoch", gorm.Expr("mfa_epoch + 1"))
		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}

		return nil
	})
}
