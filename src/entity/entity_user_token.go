package entity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"
)

// ErrInvalidActionToken cobre token inexistente, usado, expirado ou de outro
// propósito. A interface pública devolve sempre o mesmo erro para não revelar
// qual condição falhou.
var ErrInvalidActionToken = errors.New("invalid action token")

// ActionTokenPurpose separa os tokens de convite dos de redefinição. Um token
// válido para um fluxo nunca serve para o outro.
type ActionTokenPurpose string

const (
	ActionTokenActivation    ActionTokenPurpose = "activation"
	ActionTokenPasswordReset ActionTokenPurpose = "password_reset"
)

// actionTokenBytes é a entropia do token enviado por e-mail. 32 bytes (256
// bits) tornam a adivinhação inviável mesmo sem rate limit.
const actionTokenBytes = 32

// EntityUserActionToken guarda apenas o hash do token. O valor em claro existe
// somente na mensagem enviada ao usuário.
type EntityUserActionToken struct {
	ID      int
	UserID  int                `gorm:"not null;index:idx_user_action_tokens_user_purpose"`
	Purpose ActionTokenPurpose `gorm:"type:varchar(32);not null;index:idx_user_action_tokens_user_purpose"`

	TokenHash string `gorm:"size:64;not null;uniqueIndex"`

	ExpiresAt time.Time `gorm:"not null;index"`
	UsedAt    *time.Time
	CreatedAt time.Time
}

// TableName fixa o nome da tabela para não depender da pluralização do GORM.
func (EntityUserActionToken) TableName() string {
	return "user_action_tokens"
}

// NewActionToken gera o token bruto (base64url) e o hash SHA-256 que vai para
// o banco. O token bruto nunca deve ser registrado em log.
func NewActionToken() (raw string, hash string, err error) {
	buf := make([]byte, actionTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}

	raw = base64.RawURLEncoding.EncodeToString(buf)

	return raw, HashActionToken(raw), nil
}

// HashActionToken devolve o SHA-256 em hexadecimal usado como chave de busca.
func HashActionToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))

	return hex.EncodeToString(sum[:])
}

// IsValidActionTokenFormat rejeita entradas malformadas antes de qualquer
// acesso ao banco. O formato canônico tem 43 caracteres e decodifica 32 bytes.
func IsValidActionTokenFormat(raw string) bool {
	if len(raw) != 43 {
		return false
	}

	decoded, err := base64.RawURLEncoding.DecodeString(raw)

	return err == nil && len(decoded) == actionTokenBytes
}
