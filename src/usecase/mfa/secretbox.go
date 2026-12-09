package mfa

import (
	"app/config"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/hkdf"
)

// ErrMFAUnavailable indica que o material de cifra não existe ou que o blob não
// pôde ser decifrado. O chamador nunca deve aceitar o segundo fator como
// fallback.
var ErrMFAUnavailable = errors.New("mfa unavailable")

const (
	// mfaKeyInfo separa a chave de MFA de outros usos do segredo JWT.
	mfaKeyInfo = "app/mfa/encryption/v1"
	// mfaKeyBytes é o tamanho exigido pelo AES-256.
	mfaKeyBytes = 32
	// nonceBytes é o tamanho do nonce do GCM.
	nonceBytes = 12
)

// SecretBox cifra e decifra segredos TOTP com AES-256-GCM. O nonce aleatório é
// prefixado ao ciphertext.
type SecretBox struct {
	key []byte
}

// NewSecretBox deriva a chave com HKDF-SHA256. Quando material está vazio, usa
// JWT_SECRET_KEY (somente desenvolvimento; em produção a variável é exigida).
func NewSecretBox(material string) (*SecretBox, error) {
	material = strings.TrimSpace(material)
	if material == "" {
		material = strings.TrimSpace(config.EnvironmentVariables.JWT_SECRET_KEY)
	}

	if material == "" {
		return nil, ErrMFAUnavailable
	}

	return &SecretBox{key: deriveMFAKey(material)}, nil
}

func deriveMFAKey(material string) []byte {
	reader := hkdf.New(sha256.New, []byte(material), nil, []byte(mfaKeyInfo))
	key := make([]byte, mfaKeyBytes)
	// hkdf lê de sha256; a falha só ocorreria com um hash inválido.
	if _, err := io.ReadFull(reader, key); err != nil {
		panic(fmt.Sprintf("hkdf: %v", err))
	}

	return key
}

// Encrypt cifra plain e amarra o blob ao userID via AAD.
func (b *SecretBox) Encrypt(plain []byte, userID int) ([]byte, error) {
	block, err := aes.NewCipher(b.key)
	if err != nil {
		return nil, ErrMFAUnavailable
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, ErrMFAUnavailable
	}

	nonce := make([]byte, nonceBytes)
	if _, err := rand.Read(nonce); err != nil {
		return nil, ErrMFAUnavailable
	}

	return gcm.Seal(nonce, nonce, plain, userAAD(userID)), nil
}

// Decrypt devolve o texto claro ou ErrMFAUnavailable. Nunca devolve blob
// parcial.
func (b *SecretBox) Decrypt(ciphertext []byte, userID int) ([]byte, error) {
	block, err := aes.NewCipher(b.key)
	if err != nil {
		return nil, ErrMFAUnavailable
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, ErrMFAUnavailable
	}

	if len(ciphertext) < nonceBytes {
		return nil, ErrMFAUnavailable
	}

	plain, err := gcm.Open(nil, ciphertext[:nonceBytes], ciphertext[nonceBytes:], userAAD(userID))
	if err != nil {
		return nil, ErrMFAUnavailable
	}

	return plain, nil
}

func userAAD(userID int) []byte {
	return []byte(fmt.Sprintf("user:%d", userID))
}
