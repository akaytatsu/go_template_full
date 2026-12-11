package entity

import "time"

// EntityUserTOTP guarda o segredo TOTP de um usuário. SecretCipher é a URL
// `otpauth://` cifrada com AES-256-GCM (AAD amarrado ao user ID). O
// LastUsedCounter impede replay do mesmo código.
type EntityUserTOTP struct {
	UserID          int    `gorm:"primaryKey"`
	SecretCipher    []byte `gorm:"type:bytea;not null"`
	Confirmed       bool   `gorm:"not null;default:false"`
	LastUsedCounter int64  `gorm:"not null;default:0"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func (EntityUserTOTP) TableName() string { return "user_totp" }

// EntityWebAuthnCredential guarda a credencial WebAuthn como JSON integral da
// biblioteca. CredentialID fica separado para a busca única no login
// descobrível.
type EntityWebAuthnCredential struct {
	ID             uint   `gorm:"primaryKey"`
	UserID         int    `gorm:"not null;index"`
	CredentialID   []byte `gorm:"type:bytea;not null;uniqueIndex"`
	CredentialJSON []byte `gorm:"type:bytea;not null"`
	SignCount      uint32 `gorm:"not null;default:0"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (EntityWebAuthnCredential) TableName() string { return "webauthn_credentials" }

// MFAStatus resume os fatores confirmados de um usuário.
type MFAStatus struct {
	TOTPConfirmed bool
	WebAuthnCount int64
}

// Confirmed indica que ao menos um segundo fator está ativo.
func (s MFAStatus) Confirmed() bool {
	return s.TOTPConfirmed || s.WebAuthnCount > 0
}

// WebAuthnCredentialInfo resume uma credencial WebAuthn para exibição ao
// próprio usuário. Não carrega o ID da credencial nem a chave pública.
type WebAuthnCredentialInfo struct {
	ID         uint
	Provider   string
	Synced     bool
	CreatedAt  time.Time
	LastUsedAt time.Time
}
